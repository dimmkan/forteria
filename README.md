# Forteria

<img src="brand/assets/forteria-horizontal.svg" alt="Forteria" width="360" />

Forteria — независимая Git-платформа с собственным брендом. Go Control Plane и Vue 3 frontend работают с PostgreSQL, Gitaly и GitLab Workhorse в versioned all-in-one Docker image. Цель проекта — полный функциональный и внешний паритет со stable GitLab Community Edition под брендом Forteria.

**Первый MVP развивается на этапе 3C.** Полная функциональная и визуальная идентичность GitLab CE ещё не достигнута; реализованный API и UI срез описан в [матрице совместимости](docs/COMPATIBILITY.md). Forteria не является продуктом GitLab Inc. и не заявляет аффилиацию с GitLab.

## Реализованные возможности

- Регистрация, вход и выход; opaque browser sessions, pre-auth и authenticated CSRF, ротация и отзыв сессий.
- Personal Access Tokens с хэшированием, сроком действия, отзывом и repository read/write scopes.
- Персональные namespaces, иерархические группы и подгруппы с атомарным rename логических путей.
- Проекты с `public`, `internal` и `private` visibility.
- Роли Guest, Reporter, Developer, Maintainer и Owner; effective permissions учитывают direct и ancestor memberships, но не sibling groups.
- Создание и удаление репозиториев через официальные Gitaly RPC с состояниями `creating`, `ready`, `failed`, `deleting`, `deleted`.
- Настоящие Git HTTP `clone`, `fetch`, `pull` и `push` через Workhorse/Gitaly с аутентификацией username + PAT.
- Чтение branches/tags, repository tree, blobs и README, список commits и commit summary.
- GitLab-style UI групп, проектов и репозитория: глобальное Menu с Projects/Groups, unified subgroups/projects tree, contextual navigation, hierarchy и breadcrumbs, desktop/mobile states.
- Полный двуязычный интерфейс RU/EN с переключателем в user popover и на login/register. Выбор применяется без reload, обновляет `<html lang>` и сохраняется только как browser-local locale preference в `localStorage`, включая logout и повторный login.
- Health checks, structured JSON logs и request IDs.
- Идемпотентный repository lifecycle, startup/periodic reconciliation и ручной recovery через `forteriactl repositories reconcile`.
- Два persistent volumes, защищённые миграции, graceful shutdown, документированные upgrade/rollback и cold backup/restore.

Ограничения и отличия от CE перечислены в [docs/COMPATIBILITY.md](docs/COMPATIBILITY.md). Issues, merge requests, CI/CD, SSH, GraphQL, LFS, container registry, Web IDE, diff/blame и другие подсистемы следующих этапов ещё не реализованы. Полная совместимость с GitLab API v4 не заявляется.

## Архитектура

- Browser → NGINX → Vue static или Go HTTP API → PostgreSQL / official Gitaly RPC.
- Git CLI → NGINX → Workhorse → Go pre-authorization → Workhorse → Gitaly SmartHTTP.
- При push Gitaly вызывает защищённые Go internal endpoints `/api/v4/internal/allowed`, `/pre_receive` и `/post_receive`.
- PostgreSQL хранит пользователей, sessions/PAT hashes, namespaces, groups, projects, memberships и repository lifecycle metadata. Git objects и refs принадлежат только Gitaly.
- Физический `repositories.relative_path` неизменяем и не зависит от namespace/project path. PostgreSQL и Gitaly не образуют общую ACID-транзакцию; recovery использует idempotent operations и reconciliation.
- Все процессы образа управляются S6 Overlay. Активный application process — `cmd/server`; `cmd/worker` не входит в runtime flow.

Для Git HTTP Workhorse подписывает служебный запрос отдельным HS256 JWT и повторяет исходные method/path/query с Basic credentials на Go authorization endpoint. Go определяет проект по canonical database identity, проверяет PAT scope и effective role и возвращает Workhorse internal contract с canonical repository и Gitaly connection. Browser cookies для Git HTTP не принимаются. Pack data и blobs передаются потоково.

Подробности и sequence diagrams: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md), зафиксированные upstream contracts: [docs/UPSTREAM.md](docs/UPSTREAM.md).

## Быстрый запуск

Требуется Docker на Linux x86_64/arm64; на Windows scripts запускаются из Git Bash с Docker Desktop. Актуальная версия — `0.4.2`; GitLab/Gitaly/Workhorse baseline — `19.6.3`.

```bash
export FORTERIA_VERSION=0.4.2
export FORTERIA_REVISION="$(git rev-parse HEAD)"
./scripts/docker-build.sh

docker run -d \
  --name forteria \
  --publish 127.0.0.1:18080:8080 \
  --volume forteria-config:/etc/forteria \
  --volume forteria-data:/var/lib/forteria \
  --env FORTERIA_EXTERNAL_URL=https://git.example.com \
  --stop-timeout 45 \
  "forteria:${FORTERIA_VERSION}"

curl --fail http://127.0.0.1:18080/health/live
curl --fail http://127.0.0.1:18080/health/ready
```

Замените `https://git.example.com` на доверенный публичный HTTPS origin. Production требует явный `FORTERIA_EXTERNAL_URL`; HTTPS должен завершаться на доверенном proxy перед NGINX. По умолчанию включены Secure cookies и выключена публичная регистрация.

Не удаляйте volumes при recreate:

- `forteria-config` → `/etc/forteria`: validated configuration и generated instance secrets;
- `forteria-data` → `/var/lib/forteria`: PostgreSQL, Git repositories, runtime state и migration markers.

### Bootstrap первого пользователя

Открытого setup endpoint и пароля по умолчанию нет. Локальный администратор создаёт первого browser-пользователя через stdin; пароль не передаётся в argv, environment или URL:

```bash
IFS= read -r -s -p 'Bootstrap password: ' password
printf '\n'
printf '%s\n' "$password" | docker exec -i forteria \
  forteriactl user create --username alice --password-stdin
unset password
```

После этого пользователь входит через обычный browser login. PAT создаются локально через `forteriactl pat create`; исходный токен показывается один раз и не должен попадать в shell history, URL или logs. Точные команды и ограничения scopes: [docs/OPERATIONS.md](docs/OPERATIONS.md).

## Разработка и проверки

Зафиксированные toolchain versions: Go `1.26.0`, Node.js `22.23.1`, PostgreSQL `16.16`. Команды выполняются из корня репозитория:

```bash
./scripts/setup.sh
npm --prefix web run dev

./scripts/check.sh
python -m pip install --target .cache/brand-python -r brand/requirements.txt
python brand/check.py
```

`setup.sh` загружает Go/npm dependencies и подготавливает development configs/secrets. Полный application stack проверяется на all-in-one image. Stage 3C E2E использует один candidate и один production container для полных RU/EN browser runs, реальные PostgreSQL, Gitaly, Workhorse, системный Git и production Playwright:

```bash
FORTERIA_IMAGE=forteria:0.4.2 FORTERIA_PORT=18110 \
FORTERIA_E2E_RUN_ID=<tracked-run> ./scripts/stage3c-e2e.sh
```

Stage 3C runner проверяет неизменные image ID и OCI revision перед каждым RU/EN run и удаляет owned disposable resources после завершения. `scripts/check.sh` выполняет Go format/tests/vet и frontend format/lint/typecheck/unit tests/build; `npm --prefix web run build:i18n` отдельно проверяет production builds для RU и EN. Дополнительные сценарии и evidence описаны в [docs/OPERATIONS.md](docs/OPERATIONS.md).

## Документация

- [Эксплуатация, bootstrap и health checks](docs/OPERATIONS.md)
- [Upgrade и ограничения rollback](docs/OPERATIONS.md#upgrade)
- [Cold backup / restore](docs/OPERATIONS.md#backup--restore)
- [Совместимость с GitLab CE](docs/COMPATIBILITY.md)
- [Архитектура и Git HTTP flows](docs/ARCHITECTURE.md)
- [Upstream versions, SHA и contracts](docs/UPSTREAM.md)
- [Visual baseline и screenshot evidence](docs/DESIGN_BASELINE.md)
- [ADR](docs/adr/)
- [Third-party notices](THIRD_PARTY_NOTICES.md)
