# Forteria

Forteria — независимый продукт с целью полного функционального и внешнего паритета со stable GitLab CE под собственным брендом. Текущий репозиторий содержит только этап 0: baseline, архитектуру, технический health service, all-in-one packaging и основу визуальной системы.

## Быстрый запуск

Требуется Docker с BuildKit. Версия установки фиксируется тегом `0.1.0`; `latest`, RC и nightly не используются.

```bash
./scripts/docker-build.sh
./scripts/docker-run.sh
curl http://127.0.0.1:8080/health/live
curl http://127.0.0.1:8080/health/ready
```

Named volumes `forteria-config` и `forteria-data` сохраняются при удалении контейнера. Для остановки: `./scripts/stop.sh`. Полный cold setup, upgrade/rollback и backup/restore: [docs/OPERATIONS.md](docs/OPERATIONS.md).

## Development

Версии: Go `1.26.x`, Node.js `22.23.1`, PostgreSQL `16.16`, Gitaly/Workhorse `19.6.3`.

```bash
./scripts/setup.sh
./scripts/check.sh
npm --prefix web run dev
```

Development design preview: `http://127.0.0.1:5173/design-preview`. Browser tests: `npm --prefix web run test:browser`; путь к Chrome можно задать через `CHROME_PATH`.

После запуска Docker runtime фактические dependency checks выполняются так:

```bash
./scripts/environment-check.sh
docker inspect --format '{{json .State.Health}}' forteria-stage0
```

## Документы

- [Upstream и внутренние контракты](docs/UPSTREAM.md)
- [Архитектура и sequence diagrams](docs/ARCHITECTURE.md)
- [Compatibility matrix](docs/COMPATIBILITY.md)
- [Visual baseline](docs/DESIGN_BASELINE.md)
- [Operations](docs/OPERATIONS.md)
- [ADR](docs/adr/)

Регистрация, проекты, группы и Git endpoints на этом этапе отсутствуют. Следующий отдельный этап — Gitaly + Workhorse integration spike; он не начат автоматически.
