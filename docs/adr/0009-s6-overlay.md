# ADR 0009: S6 Overlay в all-in-one image

Статус: принято. Дата: 2026-12-13.

All-in-one image использует S6 Overlay как lightweight PID 1 и process supervisor. Он обеспечивает reaping, signal proxying, service dependencies и finish scripts без systemd.

NGINX зависит от Go, Go и Workhorse зависят от PostgreSQL/Gitaly readiness. На SIGTERM сначала останавливаются NGINX и Go для прекращения новой работы, затем Workhorse и Gitaly; PostgreSQL останавливается последним после fast shutdown. Entrypoint выполняет config validation, idempotent initialization и migration locking до запуска supervisor.

Secrets генерируются случайно при первом bootstrap в `/etc/forteria/secrets` с restrictive permissions или предоставляются пользователем; значения не встраиваются и не логируются. Persistent config/data volumes переживают замену контейнера.
