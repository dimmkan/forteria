# Архитектура Forteria

Статус: этап 3C, глобальное Menu и двуязычный RU/EN UI; group/subproject navigation, project/repository UI, browser auth, hierarchical groups и effective permissions сохранены. Целевой baseline и источники: [UPSTREAM.md](UPSTREAM.md). Forteria развивается до полного функционального и внешнего паритета со stable GitLab CE; текущий vertical slice не является реализацией всего MVP.

## Компоненты

```mermaid
flowchart LR
  Browser[Browser / Vue 3] --> N[NGINX]
  Git[Git CLI HTTP] --> N
  N -->|API, health, static| Go[Go Control Plane]
  N -->|Git HTTP| W[GitLab Workhorse]
  W -->|pre-authorization| Go
  W -->|SmartHTTP gRPC| G[Gitaly]
  Go -->|metadata SQL| P[(PostgreSQL)]
  Go -->|official gRPC only| G
  G -->|allowed / pre_receive / post_receive| Go
  G --> R[(Repository storage)]
```

Go Control Plane — один модульный монолит. `httpapi` публикует browser/API и health; `internalapi` слушает только loopback или Unix socket и аутентифицирует Workhorse/Gitaly отдельными секретами. `httpapi.Authenticator` централизованно применяет PAT route policy до resource lookup/mutation: repository-only scopes не разрешают general API, а новые PAT routes по умолчанию запрещены. `auth`, `namespaces`, `groups`, `projects`, `permissions`, `repositories`, `gitaly`, `githttp` содержат доменные порты и orchestration. `database`, `config`, `observability` — инфраструктура. Vue никогда не вызывает Gitaly.

`cmd/server` — единственный активный процесс приложения. `cmd/worker` зарезервирован для recovery и фоновых задач следующих этапов; `cmd/forteriactl` — для администрирования и защищённого bootstrap. Пустые команды не выполняют бизнес-операций.

## Ownership данных

| Данные | Владелец | Правила |
|---|---|---|
| Users, sessions, PAT hashes | PostgreSQL через Go `auth` | Opaque tokens, только хэши |
| Namespaces, groups, projects, memberships | PostgreSQL через соответствующие модули | Recursive CTE и transactions |
| Effective permissions | Go `permissions` + PostgreSQL | Единая точка авторизации |
| Repository metadata и lifecycle | PostgreSQL `projects/repositories` | Canonical project ID, immutable `relative_path` |
| Git objects, refs, HEAD | Только Gitaly | Весь доступ через official RPC |
| Static frontend | Vue build, раздаёт NGINX | Никаких прямых обращений к storage |
| Секреты | Файлы `/etc/forteria/secrets` | Отдельные Workhorse и Gitaly/internal secrets, restrictive permissions |

PostgreSQL и Gitaly не образуют распределённую ACID-транзакцию. Lifecycle operations идемпотентны, сохраняют состояния и восстанавливаются reconciliation. Per-project PostgreSQL advisory lock сериализует prepare, Gitaly mutation и terminal CAS между CLI и reconciler; CAS повторно проверяет state, operation ID/kind. Pack data и blobs передаются потоково с context cancellation, deadlines и limits.

## Deployment processes

All-in-one OCI image содержит S6 Overlay, NGINX, Forteria Go server, Workhorse, Gitaly, PostgreSQL и собранный Vue static. Rails, Sidekiq и systemd отсутствуют. Постоянные данные:

- `/etc/forteria`: validated configuration, generated instance secrets;
- `/var/lib/forteria/postgresql`: PostgreSQL cluster;
- `/var/lib/forteria/repositories`: единственный Gitaly storage `default`;
- `/var/lib/forteria/run`, `/var/lib/forteria/tmp`: runtime sockets и temporary files;
- `/var/lib/forteria/state`: idempotent initialization/migration markers.

Публичен только NGINX. Go internal API и Gitaly используют Unix sockets. PostgreSQL слушает loopback. Entrypoint валидирует конфигурацию, создаёт каталоги и недостающие случайные секреты без вывода значений, сериализует migrations с PostgreSQL advisory lock. S6 завершает ingress/Go, затем Workhorse/Gitaly, PostgreSQL последним.

Development использует те же реальные PostgreSQL, Gitaly и Workhorse, но процессы запускаются scripts для диагностики. Docker — distribution runtime.

## Sequence diagrams

### Browser login

```mermaid
sequenceDiagram
  actor U as Browser
  participant N as NGINX
  participant A as Go auth/httpapi
  participant P as PostgreSQL
  U->>N: GET /auth/csrf
  N->>A: forward
  A->>P: store digest(random pre-auth session + CSRF), expiration
  A-->>U: HttpOnly pre-auth cookie + CSRF token, no-store
  U->>A: POST /auth/login (credentials, pre-auth cookie, CSRF)
  A->>P: atomically consume pre-auth credential; user + Argon2id lookup
  A->>A: verify password, rotate to authenticated session and new CSRF
  A->>P: revoke pre-auth + store hash(random authenticated session/CSRF)
  A-->>U: new HttpOnly Secure SameSite=Lax cookie + user DTO + CSRF
```

### Create nested group

```mermaid
sequenceDiagram
  actor U as Browser
  participant G as Go groups
  participant R as Go permissions
  participant P as PostgreSQL
  U->>G: POST /api/v4/groups (parent_id, path, visibility)
  G->>R: authorize create subgroup
  R->>P: direct + ancestor memberships
  G->>P: transaction: parent lock, cycle/type/depth checks
  G->>P: validate sibling path/full_path and inherited visibility
  G->>P: insert parent_id, path, full_path, depth
  G-->>U: created group DTO
```

### Create project

```mermaid
sequenceDiagram
  actor U as Browser
  participant A as Go projects
  participant R as Go permissions
  participant P as PostgreSQL
  participant G as Gitaly
  U->>A: POST /api/v4/projects
  A->>R: authorize namespace
  A->>P: insert project/repository state=creating, immutable relative_path
  A->>G: RepositoryService.CreateRepository
  alt RPC succeeded
    A->>P: compare-and-set creating -> ready
    A-->>U: project DTO
  else definitive RPC failure
    A->>P: compare-and-set creating -> failed + safe error code
    A-->>U: failure; explicit retry uses the same immutable path
  else timeout/cancellation with uncertain outcome
    A->>P: remain creating + operation metadata
    A-->>U: failure; startup/periodic reconciliation rechecks RepositoryExists
  end
```

### Git clone / fetch / pull

```mermaid
sequenceDiagram
  actor C as Git CLI
  participant N as NGINX
  participant W as Workhorse
  participant A as Go authorization
  participant G as Gitaly
  C->>N: GET info/refs?service=git-upload-pack
  N->>W: Git HTTP request
  W->>A: pre-authorize original path + Basic credentials
  A-->>W: workhorse JSON, canonical Repository + GitalyServer
  W->>G: InfoRefsUploadPack (stream)
  G-->>C: ref advertisement
  C->>W: POST git-upload-pack
  W->>A: pre-authorize
  W->>G: PostUploadPackWithSidechannel
  G-->>C: streamed pack via sidechannel
```

### Git push

```mermaid
sequenceDiagram
  actor C as Git CLI
  participant W as Workhorse
  participant A as Go authorization/internalapi
  participant G as Gitaly
  C->>W: GET info/refs?service=git-receive-pack + PAT
  W->>A: pre-authorize receive-pack
  A-->>W: GL_ID, GL_USERNAME, GL_REPOSITORY, canonical Repository
  W->>G: InfoRefsReceivePack
  C->>W: POST git-receive-pack (pack stream)
  W->>G: PostReceivePack first message + streamed data
  G->>A: /api/v4/internal/allowed (changes)
  A-->>G: permission decision
  G->>A: /api/v4/internal/pre_receive
  G->>G: apply refs and objects
  G->>A: /api/v4/internal/post_receive
  G-->>C: streamed receive report
```

### Browse repository tree

```mermaid
sequenceDiagram
  actor B as Browser
  participant A as Go httpapi/repositories
  participant R as Go permissions
  participant G as Gitaly
  B->>A: GET project tree (project ID, path, ref)
  A->>R: authorize read repository
  A->>G: FindDefaultBranchName if ref absent
  A->>G: GetTreeEntries (limit/offset или page_token)
  A-->>B: tree DTO; пустой repository -> []
  opt raw file
    A->>G: TreeEntry (ref + path, limit=1, OID/metadata)
    A->>G: GetBlob (stream chunks)
    A-->>B: streamed raw body с request cancellation
  end
```

### Rename root group

```mermaid
sequenceDiagram
  actor U as Browser
  participant G as Go groups
  participant P as PostgreSQL
  U->>G: PATCH group path
  G->>P: transaction + lock root
  G->>P: validate Owner role and sibling/global path uniqueness
  G->>P: recursive CTE select descendants FOR UPDATE
  G->>P: atomically replace root full_path and descendant prefixes
  G-->>U: renamed logical paths
  Note over P: repository relative_path values remain unchanged
```

### Delete project

```mermaid
sequenceDiagram
  actor U as Browser
  participant A as Go projects
  participant P as PostgreSQL
  participant G as Gitaly
  U->>A: DELETE /api/v4/projects/:id
  A->>P: authorize Owner/Maintainer policy; ready -> deleting
  A->>G: RepositoryService.RemoveRepository
  alt repository absent or removed
    A->>P: deleting -> deleted (tombstone)
    A-->>U: accepted result
  else temporary failure
    A->>P: remain deleting with retry metadata
    A-->>U: failure; recovery resumes deletion
  end
```

## Health contract

`GET /health/live` проверяет только работоспособность HTTP process и возвращает 200. `GET /health/ready` выполняет реальные PostgreSQL `SELECT 1`, Gitaly RPC `ServerInfo` и Workhorse readiness HTTP request; любая обязательная ошибка даёт 503 с per-dependency statuses. Обе конечные точки не требуют аутентификации и не раскрывают DSN, socket secrets или внутренние paths.
