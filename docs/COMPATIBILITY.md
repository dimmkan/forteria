# Совместимость с GitLab CE

Baseline: GitLab CE source `19.6.3`, см. [UPSTREAM.md](UPSTREAM.md). Матрица описывает только реализованный срез и не заявляет полную совместимость API v4 или UI.

Статусы: `verified` — фактически проверено в unit/integration/browser/E2E; `foundation` — технический контракт реализован, baseline parity ограничен; `planned` — не реализовано.

## API и internal flows

| Endpoint / flow | Baseline source | Статус | Отличия / ограничения | Фактическая проверка |
|---|---|---|---|---|
| `GET /health/live` | Forteria technical contract | verified | Не GitLab API | Go unit + real HTTP + Docker |
| `GET /health/ready` | Forteria technical contract | verified | PostgreSQL/Gitaly/Workhorse statuses | Real dependencies + Docker healthcheck |
| Personal Access Tokens | `doc/api/personal_access_tokens.md` | foundation | Только `forteriactl`; SHA-256 digest, expiration/revocation, read/write scopes | Real Git + negative PAT matrix |
| Projects create/get/delete | `lib/api/projects.rb` | foundation | Только `forteriactl`, personal namespace, owner membership; REST CRUD отсутствует | Real Gitaly/PostgreSQL lifecycle, deterministic concurrent CLI/reconciler create/delete, in-flight create/delete RPC cancellation with advisory-lock/backend cleanup and reconcile, 20 regular + 20 race stress iterations, restart/recreate |
| `GET /projects/:id/repository/branches` | `lib/api/branches.rb`, `lib/api/entities/branch.rb` | foundation | Read only; numeric ID; `page`, `per_page`, `page_token`; без search/sort; `merged/protected` и protection flags фиксированы; relative `web_url` | Real branches/default + pagination bounds |
| `GET /projects/:id/repository/tags` | `lib/api/tags.rb`, `lib/api/entities/tag.rb` | foundation | Read only; без search/sort/version; releases всегда `null`; relative DTO subset | Real lightweight/annotated tag |
| `GET /projects/:id/repository/tree` | `lib/api/repositories.rb`, `lib/api/entities/tree_object.rb` | foundation | `ref`, `path`, `recursive`, bounded legacy/keyset pagination; `with_last_commit` не реализовано | Real E2E: omitted/empty root path, default/explicit ref, recursive, legacy/keyset pages; nested/encoded/Unicode paths; empty root `200 []`; missing path/ref и unauthorized private `404` |
| `GET /projects/:id/repository/files/:file_path/raw` | `lib/api/files.rb` | foundation | `ref` + URL-encoded nested path; streaming; LFS и metadata HEAD отсутствуют | Real raw blob, MIME, missing/traversal paths |
| `GET /projects/:id/repository/commits` | `lib/api/commits.rb`, `lib/api/entities/commit.rb` | foundation | `ref_name`, bounded pagination; filters/stats/diff/all отсутствуют | Real list + root/second commits |
| `GET /projects/:id/repository/commits/:sha` | `lib/api/commits.rb`, `lib/api/entities/commit.rb` | foundation | Commit summary без stats/diff/comments; relative `web_url` | Real SHA + missing SHA |
| Git HTTP upload/receive pack | `repositories/git_http_controller.rb`, Workhorse sources | verified | Username + PAT; public anonymous read; canonical numeric project identity; personal namespace only | System Git clone/fetch/pull/push, branches/tags, second clone |
| `/api/v4/internal/allowed` | `lib/api/internal/base.rb`, Gitaly `internal/gitlab/http_client.go` | verified | Loopback + `Gitlab-Shell-Api-Request`; повторная membership и canonical relative_path проверка | Real receive-pack + public NGINX 404 |
| `/api/v4/internal/pre_receive` | те же sources | verified | Возвращает только `reference_counter_increased`; reference counters следующих этапов отсутствуют | Real push |
| `/api/v4/internal/post_receive` | те же sources | verified | `reference_counter_decreased` и empty messages; async jobs отсутствуют | Real push |
| Auth/users/groups/settings REST/UI | `lib/api/users.rb`, `lib/api/groups.rb` | planned | Вне vertical slice | Следующие этапы |

Все repository read endpoints используют только official Gitaly RPC. Private project скрывается как 404 для authenticated unauthorized actor и anonymous API caller. Git HTTP missing/invalid credentials возвращает 401 и `WWW-Authenticate` без token details. Pack/blob payloads не буферизуются целиком в Go.

## UI flows

| Flow | Baseline source | Статус | Отличия | Фактическая проверка |
|---|---|---|---|---|
| AppShell и brand | `super_sidebar/`, `framework/super_sidebar.scss` | foundation | Forteria horizontal lockup + light theme; product navigation отсутствует | Production screenshots 1440/375, keyboard, console/network |
| Icons/manifest | Forteria approved master | verified | Все производные из одного PNG; local assets only | Dimensions/MIME/ICO/maskable + production asset checksum |
| Base controls | Pajamas `140.0.2`, framework buttons/forms/flash | foundation | Development preview primitives | Vitest + Playwright states |
| Login/registration | `app/views/devise/`, profile sources | planned | Не входит в этап | — |
| Project tree/blob/README UI | repository sources | planned | REST-only vertical slice | — |
| Groups/members/settings | GitLab CE sources | planned | Не входит в этап | — |

Screenshots: `docs/screenshots/home-{1440,375}.png`, `design-preview-{1440,375}.png`. Они подтверждают brand installation и foundation tokens, а не полный GitLab visual parity.
