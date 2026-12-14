# Forteria

<img src="brand/assets/forteria-horizontal.svg" alt="Forteria" width="360" />

Forteria — независимый продукт с целью полного функционального и внешнего паритета со stable GitLab CE под собственным брендом. Этап 1 содержит настоящий vertical slice: PostgreSQL metadata и PAT → Go authorization → Workhorse → Gitaly SmartHTTP, repository read API, lifecycle/reconciliation, all-in-one runtime и полное семейство Forteria brand assets.

## Быстрый запуск

Требуется Docker с BuildKit. Версия установки — `0.2.0`; baseline GitLab/Gitaly/Workhorse — `19.6.3`.

```bash
./scripts/docker-build.sh
./scripts/docker-run.sh
curl http://127.0.0.1:18080/health/live
curl http://127.0.0.1:18080/health/ready
```

Named volumes `forteria-stage1-config` и `forteria-stage1-data` сохраняются при удалении контейнера. Для остановки: `./scripts/stop.sh`. Технические пользователи, проекты и PAT создаются локально через `forteriactl`, без открытого setup endpoint. Подробнее: [docs/OPERATIONS.md](docs/OPERATIONS.md).

## Git HTTP и repository API

Git URL: `http://127.0.0.1:18080/<username>/<project>.git`. Аутентификация — username + PAT через credential helper/askpass. Поддерживаются clone/fetch/pull/push, ветки и теги.

Реализован read-only срез `/api/v4/projects/:id/repository/{branches,tags,tree,commits,files/.../raw}`. Точные ограничения перечислены в [COMPATIBILITY.md](docs/COMPATIBILITY.md); полная API v4 совместимость не заявляется.

Воспроизводимый системный Git E2E против all-in-one image:

```bash
export FORTERIA_VERSION=0.2.0
./scripts/docker-build.sh
DOCKER_CONTEXT=desktop-linux FORTERIA_PORT=18080 \
  ./scripts/stage1-e2e.sh > .cache/stage1-e2e.log 2>&1
```

Suite включает second clone, nested files, main/feature/tag, negative authorization, restart/recreate persistence, lifecycle recovery и проверку отсутствия PAT в logs.

## Development

Версии: Go `1.26.x`, Node.js `22.23.1`, PostgreSQL `16.16`, Gitaly/Workhorse `19.6.3`.

```bash
./scripts/check.sh
npm --prefix web run test:browser
python brand/check.py
```

Development design preview: `http://127.0.0.1:5173/design-preview`. Production browser check: `FORTERIA_BASE_URL=http://127.0.0.1:18080 npm --prefix web run test:browser`.

Brand source хранится в `brand/source/forteria-master.png`; производные и usage notes — в [brand/README.md](brand/README.md). Runtime не зависит от внешних image hosts.

## Документы

- [Upstream и внутренние контракты](docs/UPSTREAM.md)
- [Архитектура и sequence diagrams](docs/ARCHITECTURE.md)
- [Compatibility matrix](docs/COMPATIBILITY.md)
- [Visual baseline](docs/DESIGN_BASELINE.md)
- [Operations](docs/OPERATIONS.md)
- [ADR](docs/adr/)

Issues, Merge Requests, CI/CD, SSH, GraphQL, LFS, registry, полноценная регистрация/login UI и repository UI относятся к следующим отдельным этапам.
