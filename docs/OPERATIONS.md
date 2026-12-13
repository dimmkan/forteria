# Эксплуатация Forteria

## Cold setup

Поддерживаемый runtime — Docker на Linux x86_64/arm64. На Windows используется Docker Desktop; Bash scripts запускаются из Git Bash. Не требуется локальный PostgreSQL, Gitaly, Workhorse, Go или Node.js для запуска image.

```bash
export FORTERIA_VERSION=0.1.0
export FORTERIA_REVISION="$(git rev-parse HEAD)"
./scripts/docker-build.sh
docker volume create forteria-config
docker volume create forteria-data
docker run -d \
  --name forteria-stage0 \
  --publish 127.0.0.1:8080:8080 \
  --volume forteria-config:/etc/forteria \
  --volume forteria-data:/var/lib/forteria \
  --stop-timeout 45 \
  forteria:0.1.0
```

Первый entrypoint создаёт PostgreSQL cluster, role/database, три независимых случайных secret и schema migration marker. Повторный запуск использует существующие состояния и не инициализирует cluster заново. Secrets не печатаются. PostgreSQL доступен только через Unix socket; Gitaly и Workhorse health — Unix sockets; наружу публикуется только явно проброшенный NGINX port.

`docker compose up --build -d` — convenience wrapper с теми же volumes. Основной сценарий остаётся `docker run`.

## Проверка

```bash
./scripts/environment-check.sh
curl --fail http://127.0.0.1:8080/health/live
curl --fail http://127.0.0.1:8080/health/ready
docker inspect --format '{{json .State.Health}}' forteria-stage0
docker logs forteria-stage0
docker stop --time 45 forteria-stage0
docker start forteria-stage0
```

`environment-check.sh` вызывает Gitaly/Workhorse version, Gitaly config validation, PostgreSQL `SELECT 1`, создаёт и удаляет временную test database и выполняет реальные HTTP live/ready requests. Для повторной проверки persistence удалите контейнер без `-v` и создайте новый с теми volumes: cluster marker, database и secrets сохранятся.

Graceful shutdown управляется S6 dependency chain: NGINX → Go → Workhorse → Gitaly → PostgreSQL. `docker stop` отправляет SIGTERM; таймаут установлен 45 секунд.

## Upgrade

1. Сделать cold backup.
2. Собрать новый numeric version tag с новым `FORTERIA_VERSION` и immutable `FORTERIA_REVISION`.
3. Остановить старый контейнер и создать новый с теми named volumes и новым image.
4. Entrypoint применит только отсутствующие migrations под PostgreSQL advisory lock и локальным migration lock.
5. Проверить readiness, logs, versioned OCI labels и functional smoke tests нового релиза.

Внутри этапа baseline GitLab `19.6.3` не меняется. Baseline update требует отдельного этапа с compatibility/migration review.

## Rollback

Остановить новый контейнер и запустить предыдущий numeric image с теми volumes только если предыдущий image поддерживает текущую schema version. Для destructive/incompatible migrations требуется явный rollback ADR; автоматический downgrade schema не выполняется. При несовместимости восстанавливается backup, сделанный до upgrade, в новые пустые volumes.

## Backup / restore

На этапе 0 поддерживается cold backup остановленного technical runtime, включая PostgreSQL и repository volume. Это не заменяет будущий online Gitaly backup API.

```bash
docker stop --time 45 forteria-stage0
docker run --rm \
  -v forteria-config:/source/config:ro \
  -v forteria-data:/source/data:ro \
  -v "$PWD/backups:/backup" \
  alpine:3.23 \
  sh -c 'cd /source && tar -czf /backup/forteria-0.1.0-config-data.tar.gz config data'
docker start forteria-stage0
```

Restore выполняется на остановленном runtime в заранее созданные пустые named volumes; существующие volumes предварительно сохраняются отдельно. Распаковываются оба каталога с сохранением ownership, затем запускается тот же numeric image. После restore проверяются migration version, readiness и отсутствие повторной инициализации. Online backup/restore и reconciliation Git metadata появятся в соответствующем следующем этапе.

## Первый администратор

Безопасный bootstrap первого администратора — отдельная следующая задача: одноразовый интерактивный `forteriactl` flow с явным вводом/передачей секрета без shell history и logs, Argon2id и принудительной ротацией. На этапе 0 пользователь и default password не создаются.

## Runtime labels

```bash
docker inspect forteria:0.1.0 --format '{{json .Config.Labels}}'
```

Labels содержат Forteria version, source revision и `dev.forteria.gitlab-ce-baseline=19.6.3`.
