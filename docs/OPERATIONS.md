# Эксплуатация Forteria

## Cold setup

Поддерживаемый runtime — Docker на Linux x86_64/arm64. На Windows используется Docker Desktop; Bash scripts запускаются из Git Bash. Для запуска image не требуется локальный PostgreSQL, Gitaly, Workhorse, Go или Node.js.

```bash
export FORTERIA_VERSION=0.2.0
export FORTERIA_REVISION="$(git rev-parse HEAD)"
./scripts/docker-build.sh
docker run -d \
  --name forteria-stage1 \
  --publish 127.0.0.1:18080:8080 \
  --volume forteria-stage1-config:/etc/forteria \
  --volume forteria-stage1-data:/var/lib/forteria \
  --stop-timeout 45 \
  forteria:0.2.0
curl --fail http://127.0.0.1:18080/health/live
curl --fail http://127.0.0.1:18080/health/ready
```

Entrypoint идемпотентно создаёт PostgreSQL cluster, role/database, три независимых случайных secret и применяет migrations под advisory lock. Секреты не печатаются и не встраиваются в image. PostgreSQL, Gitaly и Workhorse health доступны через Unix sockets; публичен только NGINX. `docker compose up --build -d` — convenience wrapper с теми же volumes.

Не удаляйте named volumes при recreate. Для обычного Docker Desktop на Windows можно задать `DOCKER_CONTEXT=desktop-linux`; scripts build и E2E принимают эту переменную.

## Технические пользователи, проекты и PAT

Открытого setup endpoint и default administrator/password нет. Для первого browser-пользователя на fresh production install sign-up не включается. Локальный администратор передаёт пароль только через stdin; `docker exec` используется с `-i`, без `-t`:

```bash
curl --fail http://127.0.0.1:18080/auth/config
# Ожидаемый ответ: {"signup_enabled":false}
IFS= read -r -s -p 'Bootstrap password: ' password
printf '\n'
printf '%s\n' "$password" | docker exec -i forteria-stage1 \
  forteriactl user create --username alice --password-stdin
unset password
docker exec forteria-stage1 forteriactl project create \
  --owner alice --path demo --name demo --visibility private
docker exec forteria-stage1 forteriactl project get --id 1
docker exec forteria-stage1 forteriactl project delete --id 1
```

`--password-stdin` читает одну строку без echo, применяет общую Argon2id policy и сохраняет encoded hash с salt и параметрами. Пароль нельзя передавать через argv, environment или URL. Интерактивный terminal stdin отклоняется: используйте показанный pipe. После создания пользователь входит через обычный HTTPS browser login.

Вызов `forteriactl user create --username <name>` без `--password-stdin` сохранён для существующих сценариев PAT-only provisioning. Такой пользователь имеет `password_hash=NULL` и не может войти в browser UI до отдельного безопасного provision пароля; отсутствие пароля не является успешным browser bootstrap.

Create повторно использует существующий logical project и immutable physical path. Delete идемпотентен; tombstone остаётся `deleted`, а повторный create того же project не создаёт repository заново.

PAT создаётся только локально и исходное значение возвращается один раз:

```bash
docker exec forteria-stage1 forteriactl pat create \
  --user alice --name local-git \
  --scopes read_repository,write_repository \
  --expires-at 2027-12-31T23:59:59Z
```

Не сохраняйте вывод в shell history, logs или отчёты. В БД находится SHA-256 digest случайного opaque token. Поддерживаются expiration, revocation и scopes `read_repository`, `write_repository`; write включает read. Revoke: `forteriactl pat revoke --user alice --id <token-id>`. Git HTTP принимает username + PAT через Basic; REST read API — `PRIVATE-TOKEN` header. Query-string tokens и browser cookies не принимаются.

## Repository lifecycle и recovery

`repositories` хранит `creating`, `ready`, `failed`, `deleting`, `deleted`, immutable `@forteria/<32 hex>.git`, operation ID/kind/timestamps/attempts и safe error code. Server запускает reconciliation при старте и каждые 5 секунд; ручной запуск:

```bash
docker exec forteria-stage1 forteriactl repositories reconcile
```

Create сначала проверяет `RepositoryExists`. Delete выполняется только с delete operation metadata; `RepositoryExists`/`RemoveRepository` подтверждают фактический результат. Timeout/cancellation оставляет операцию для retry. Нет общей ACID-транзакции PostgreSQL/Gitaly.

### Real-service lifecycle и in-flight cancellation

```bash
FORTERIA_IMAGE=forteria:0.3.0-review-fixes ./scripts/stage2-lifecycle-e2e.sh
```

Runner создаёт отдельные fresh container/volumes, скачивает Gitaly source по commit `4db0741a3c6c58a8fd81b94d8f503529a403f9e4`, добавляет test-only control barrier к `CreateRepository`/`RemoveRepository` и собирает instrumented binary с official auxiliary binaries. Затем выполняется `go test -count=1 -v ./internal/repositories` против реальных PostgreSQL и Gitaly. Production image этот instrumentation не содержит, network control endpoint не создаётся.

Для детерминированного cancellation periodic application reconciler в test container останавливается после readiness; recovery выполняется явно из test lifecycle. Test process получает `FORTERIA_TEST_DATABASE_URL`, `FORTERIA_TEST_GITALY_SOCKET`, `FORTERIA_TEST_GITALY_TOKEN_FILE`, `FORTERIA_TEST_GITALY_CONTROL_DIR=/control` и `FORTERIA_TEST_GITALY_LOG=/control/gitaly.log`. Файл `control/block` содержит immutable relative path блокируемого RPC; `control/started` подтверждает in-flight entry. После context cancellation runner проверяет `grpc.code=Canceled` в логе реального Gitaly, recoverable lifecycle, advisory locks, repeated reconcile и tombstone metadata. Логи сохраняются в `.cache/stage2-lifecycle-<run>/`; containers/volumes остаются для независимой проверки.

## Stage 1 Git E2E

Основной сценарий использует реальные PostgreSQL, Gitaly, Workhorse, NGINX и системный Git на host, порт `18080`, новые container и named volumes. Существующие volumes не удаляются.

```bash
export FORTERIA_VERSION=0.2.0
export FORTERIA_REVISION="$(git rev-parse HEAD)"
./scripts/docker-build.sh
DOCKER_CONTEXT=desktop-linux FORTERIA_PORT=18080 \
  ./scripts/stage1-e2e.sh > .cache/stage1-e2e.log 2>&1
```

Suite проверяет empty clone, README/nested files, main/feature/tag, fetch/pull, independent second clone, commits в обоих направлениях, repository API, idempotent lifecycle, recovery fixtures, graceful restart, recreate на тех же volumes, negative authorization matrix, disconnect, healthcheck и отсутствие PAT в logs. PAT передаётся через временный `GIT_ASKPASS` и stdin curl config; remote URLs, process arguments и отчёты его не содержат. На Windows suite использует native temp paths и изолированный Git credential config.

После HTTP readiness Docker health inspection имеет bounded retry внутри прежнего timeout. Каждая неуспешная попытка выводит exit code, sanitized stderr и доступный container state; исчерпание бюджета остаётся FAIL. `scripts/stage1-readiness-harness-test.sh` проверяет transient 127 с последующей делегацией настоящему Docker и persistent failure на отдельном disposable container. Для stress задаются `FORTERIA_WORKHORSE_RESTART_ITERATIONS=20`, уникальные `FORTERIA_E2E_RUN_ID`, ports и named volumes.

Последние строки результата: `STAGE1_E2E_RESULT=PASS`, container и volume names. Контейнер остаётся для browser/production проверок; временные host credentials удаляются trap. Для диагностики используются `docker logs <container>` без вывода сохранённых PAT.

## Проверка и graceful shutdown

```bash
./scripts/environment-check.sh
curl --fail http://127.0.0.1:18080/health/live
curl --fail http://127.0.0.1:18080/health/ready
docker inspect --format '{{json .State.Health}}' forteria-stage1
docker stop --time 45 forteria-stage1
docker start forteria-stage1
```

`environment-check.sh` вызывает версии/config validation, PostgreSQL `SELECT 1`, temporary database и live/ready requests. S6 завершает NGINX и Go, затем Workhorse/Gitaly, PostgreSQL последним. Runtime socket files очищаются перед restart service; `libiconv` зарегистрирован через system loader для bundled Gitaly Git.

## Upgrade

1. Сделать cold backup.
2. Собрать новый numeric version tag с новым `FORTERIA_VERSION` и immutable `FORTERIA_REVISION`.
3. Остановить старый контейнер и создать новый с теми named volumes и новым image.
4. Entrypoint применит только отсутствующие migrations под PostgreSQL advisory lock и локальным migration lock.
5. Проверить readiness, logs, OCI labels, Git clone/fetch/push и repository API.

Baseline GitLab `19.6.3` внутри этапа не меняется. Rollback на предыдущий image допустим только если он поддерживает текущую schema version; автоматический downgrade не выполняется. Для несовместимой schema восстановите backup в новые пустые volumes.

## Backup / restore

Поддерживается cold backup остановленного runtime, включая PostgreSQL и repository volume.

```bash
docker stop --time 45 forteria-stage1
docker run --rm \
  -v forteria-stage1-config:/source/config:ro \
  -v forteria-stage1-data:/source/data:ro \
  -v "$PWD/backups:/backup" \
  alpine:3.23 \
  sh -c 'cd /source && tar -czf /backup/forteria-0.2.0-config-data.tar.gz config data'
docker start forteria-stage1
```

Restore выполняется на остановленном runtime в заранее созданные пустые named volumes с сохранением ownership. После restore проверяются migration version, readiness, repository SHA и отсутствие повторной инициализации. Online Gitaly backup API относится к следующим этапам.

## Известная регрессия stage 0

Повторный smoke старого `forteria:0.1.0` выявил отсутствие `libiconv.so.2` у bundled Gitaly Git и stale Workhorse health socket после crash-loop. В `0.2.0` добавлены loader registration и очистка socket перед запуском. Также annotated-тег `stage-0` указывает на `79147af`, тогда как technical foundation HEAD — `6b6bc91`; тег и история не изменялись.


## Stage 2 browser authentication

Production defaults: `FORTERIA_ENV=production`, `FORTERIA_SIGNUP_ENABLED=false`, `FORTERIA_SECURE_COOKIES=true`, `FORTERIA_SESSION_TTL=168h`. Sign-up остаётся выключен, пока администратор явно не разрешит публичную регистрацию. Для local HTTP development необходимо явно задать:

```bash
FORTERIA_ENV=development
FORTERIA_SECURE_COOKIES=false
FORTERIA_SIGNUP_ENABLED=true
```

Production отклоняет `FORTERIA_SECURE_COOKIES=false`. HTTPS termination и доверенный proxy должны обеспечивать защищённый browser channel. Session cookie — `forteria_session`, `HttpOnly`, `SameSite=Lax`, `Path=/`; сессии absolute-expire и revocable. До login/register anonymous `GET /auth/csrf` выдаёт отдельную `forteria_pre_auth_session` с теми же cookie flags и 30-minute TTL; в PostgreSQL сохраняются только SHA-256 digests. Login/register требуют `X-CSRF-Token`, одноразово отзывают pre-auth credential и возвращают новую authenticated session + CSRF. Logout — только POST с authenticated CSRF. Пароли используют Argon2id `m=65536 KiB`, `t=3`, `p=2`, 16-byte salt и 32-byte key. На локальном Docker Desktop CPU verification занимает порядка десятков миллисекунд; перед production rollout параметры следует повторно откалибровать под целевую CPU/latency budget, не снижая их для устранения таймаутов.

Browser login throttle process-local: пять неудачных попыток по remote address/login блокируют дальнейшие попытки на минуту. Дополнительный distributed rate limit остаётся задачей последующего horizontal scaling этапа.

Fresh production bootstrap и реальный Chromium login/logout проверяются без включения sign-up:

```bash
FORTERIA_IMAGE=forteria:0.3.0-review-fixes FORTERIA_PORT=18088 \
  ./scripts/stage2-bootstrap-e2e.sh
```

Suite не выводит пароль, проверяет encoded Argon2id hash, pre-auth CSRF, неверный пароль, session rotation/replay, logout, cookie flags, process arguments, container environment, logs и sanitized evidence.

## Groups и repository paths

`forteriactl project create` принимает дополнительный `--namespace <full_path>` для создания project в group namespace. Browser/API используют `namespace_id`. Rename группы атомарно меняет logical `full_path` descendants и не перемещает Gitaly repository. Старые Git/Web URLs в этапе 2 не перенаправляются; после rename клиенты должны обновить remote URL. Empty immediate delete отличается от GitLab delayed deletion: groups с projects/subgroups не удаляются, включая сохранённые lifecycle tombstones.

## Stage 2 upgrade и rollback

Upgrade проверяется с OCI revision `55a6b24aa239bc74e3430546bdb933aa4841aaad`: остановите stage-1 container, создайте новый container с теми же config/data volumes и новым image. Migration `000003_auth_groups` additive и сохраняет legacy users/namespaces/projects/repositories/PAT. Case-insensitive duplicates, если они были созданы вручную в stage-1, остановят migration без частичного применения; такой конфликт требуется разрешить из backup до повторного upgrade.

После migration откат на stage-1 image с текущими volumes несовместим: stage-1 code не знает новые обязательные namespace fields и constraints. Rollback выполняется только cold restore предварительно созданного backup в новые пустые volumes, с последующим запуском совместимого image. Существующие пользовательские volumes не удаляются.

```bash
FORTERIA_IMAGE=forteria:0.3.0-review-fixes FORTERIA_PORT=18087 ./scripts/stage2-upgrade-e2e.sh
```

Для additive session migration дополнительно проверяется upgrade с предыдущего stage-2 image `b3a82633…`, включая сохранение browser session и последующую authenticated CSRF rotation:

```bash
FORTERIA_IMAGE=forteria:0.3.0-review-fixes \
FORTERIA_STAGE1_IMAGE=forteria-stage2-review-b3a82633:local \
FORTERIA_UPGRADE_BASE_KIND=stage2 \
FORTERIA_UPGRADE_BASE_REVISION=b3a82633efefafe65b6025b9741e1ada82a5eaeb \
FORTERIA_PORT=18089 ./scripts/stage2-upgrade-e2e.sh
```

Suite создаёт disposable base fixture, проверяет PAT push/fetch после upgrade, migration versions `000003`/`000004`, immutable `relative_path`, cold backup и restore в новые volumes. Результаты `STAGE2_UPGRADE_E2E_RESULT=PASS` и `COLD_BACKUP_RESTORE=PASS` подтверждают именно эти сценарии.

## Stage 3 project/repository UI

### Доверенный external URL

`FORTERIA_EXTERNAL_URL` — единственный источник абсолютных project `web_url` и `http_url_to_repo`, включая clone controls и empty-repository instructions. Request `Host`, `Forwarded`, `X-Forwarded-Host` и `X-Forwarded-Proto` на эти значения не влияют. Physical `relative_path` из external URL не формируется и не изменяется.

Production требует явный HTTPS origin и сохраняет `FORTERIA_SECURE_COOKIES=true`:

```bash
docker run -d \
  --name forteria-stage1 \
  --publish 127.0.0.1:18080:8080 \
  --volume forteria-stage1-config:/etc/forteria \
  --volume forteria-stage1-data:/var/lib/forteria \
  --env FORTERIA_EXTERNAL_URL=https://git.example.com \
  --stop-timeout 45 \
  forteria:0.4.2
```

Здесь HTTPS завершается на доверенном proxy перед NGINX; внешние clone/web links остаются HTTPS. Development может использовать фактический local HTTP endpoint:

```bash
FORTERIA_ENV=development \
FORTERIA_SECURE_COOKIES=false \
FORTERIA_EXTERNAL_URL=http://127.0.0.1:18080 \
  ./scripts/docker-run.sh
```

Если development variable не задана, используется только детерминированный default `http://127.0.0.1:18080`. Допустим explicit port только из десятичных цифр в диапазоне `1–65535`; port `0`, signed/whitespace/non-numeric values, trailing `:` без номера и неоднозначный unbracketed IPv6 отклоняются. Bracketed IPv6 разрешён с валидным port или без него. Trailing `/` нормализуется. Разрешены только `http`/`https`, обязательный hostname и root path пустой или `/`. Userinfo, query, fragment и non-root path отклоняются при startup: path-based deployment текущие NGINX/router не поддерживают. Production без variable или с HTTP/malformed URL не запускается. Общий Go validator выполняется entrypoint до записи persistent configuration, migrations и запуска PostgreSQL/Gitaly/Workhorse/application services.

Accepted/rejected matrix для production и development, ранний отказ entrypoint, healthy valid startup и Secure cookies проверяются на реальном image:

```bash
FORTERIA_IMAGE=forteria:0.4.2 ./scripts/stage3-external-url-e2e.sh
```

При upgrade из stage-1/stage-2 задайте production variable до создания нового container на прежних volumes. Старые images игнорируют эту переменную, новый image требует её; migrations и immutable repository paths от неё не зависят. E2E передаёт фактический scheme/host/port каждого test endpoint, а production fixtures используют HTTPS origin для модели TLS termination.

Версия image: `forteria:0.4.2`. Миграция `000005_project_ui` additive добавляет description; обязательные stage-2 users/sessions/groups/memberships/projects/repositories сохраняются. Upgrade script также проверяет `000005`, две browser sessions и group membership на stage-2 base `6b668c588841941438f35d5f86e380485abeefdc`.

```bash
FORTERIA_IMAGE=forteria:0.4.2 FORTERIA_PORT=18099 ./scripts/stage3-e2e.sh
FORTERIA_IMAGE=forteria:0.4.2 FORTERIA_PORT=18100 ./scripts/stage2-upgrade-e2e.sh
FORTERIA_IMAGE=forteria:0.4.2 FORTERIA_STAGE1_IMAGE=forteria:0.3.0 \
FORTERIA_UPGRADE_BASE_KIND=stage2 \
FORTERIA_UPGRADE_BASE_REVISION=6b668c588841941438f35d5f86e380485abeefdc \
FORTERIA_PORT=18101 ./scripts/stage2-upgrade-e2e.sh
```

Stage-3 suite использует production image, настоящий Linux/Windows Git client через Workhorse/Gitaly и отдельный `web/playwright.stage3.config.ts`. Проверяются public/internal/private API/UI/Git, roles/CSRF/PAT, rename/immutable physical path, immediate delete/tombstone, raw byte identity ≥ 1 000 000 bytes, XSS-safe Markdown/blob, same-name branch/tag через `ref_type` и restart persistence. Screenshots и sanitized evidence находятся в `.cache/stage3-browser/` и `.cache/stage3-e2e-<run>/`.

Standard production Playwright запускается только против отдельного general development/E2E target с `signup_enabled=true`:

```bash
FORTERIA_IMAGE=forteria:0.4.2 FORTERIA_PORT=18130 \
FORTERIA_E2E_RUN_ID=<tracked-run> ./scripts/stage3-standard-browser-e2e.sh
```

Runner закрепляет run ID и role `general` в Docker labels, проверяет фактический container ID до и после suite, читает `/auth/config` и записывает sanitized baseURL, role и `signup_enabled`. Ожидаемый результат — `4 passed, 2 skipped`; skips относятся только к development design preview. Bootstrap/security suite по-прежнему использует отдельный `signup_enabled=false` target и ожидаемый `403` на registration; standard runner не выбирает этот target и не переключает baseURL после старта.

### Release process orchestration

`scripts/stage3_release.py` принимает JSON plan с уникальным `run_id`, списком `gates`, командой, timeout и environment каждого gate. Каждый process запускается с PID и OS handle; stdout/stderr направляются в отдельный log текущего evidence directory. Только orchestrator пишет `release-result.json` и `result.txt`, после фактического reap и закрытия process tree всех children. Промежуточные counts и строки `PASS` в child logs не являются release verdict.

Policy `abort-and-wait` при первом failed gate фиксирует release `ABORTED`, дожидается уже запущенные gates до их terminal states и не засчитывает последующие completions как release evidence (`IGNORED_AFTER_ABORT`). Policy `wait-all` дожидается все gates и возвращает `FAIL`, если хотя бы один завершился ошибкой. Timeout всегда даёт `ABORTED`, завершает оставшиеся tracked process trees и ожидает их reap. На Windows используется Job Object с `KILL_ON_JOB_CLOSE`, на POSIX — отдельная process group; после normal completion оставшиеся descendants также завершаются.

```bash
python scripts/stage3_release.py --plan <plan.json> --evidence <new-evidence-directory>
python scripts/stage3-release-harness-test.py
```

Harness детерминированно проверяет normal completion, timeout/reap, late PASS после abort, failing gate среди parallel jobs и отсутствие живого grandchild после завершения. Для external URL matrix задаётся timeout `900` секунд: прежний полный matrix занял около 205 секунд от первого container до terminal result, поэтому budget сохраняет более чем четырёхкратный запас. Timeout не заменяет ожидание child; accepted/rejected cases принимаются только с фактическими terminal/healthy states текущего tracked run.

Сборка release-candidate выполняется только из committed archive:

```bash
REVISION="$(git rev-parse HEAD)"
git archive --format=tar HEAD | docker build \
  --build-arg VERSION=0.4.2 --build-arg REVISION="$REVISION" \
  --tag forteria:0.4.2 -
```

Project rename не создаёт redirect: старый logical Web/Git URL прекращает работать, numeric project ID и physical `relative_path` сохраняются. Delete немедленный и отличается от CE delayed deletion; tombstone сохраняет group nonempty semantics. Raw blob отдаётся streaming с `nosniff` и attachment, inline разрешён только для raster images. Repository-only PAT scopes остаются ограничены repository reads и не допускаются к general project list/show/update/delete.

## Stage 3B group UI

```bash
export PATH="/c/Program Files/Docker/Docker/resources/bin:$PATH"
export DOCKER_CONTEXT=desktop-linux
FORTERIA_IMAGE=forteria:0.4.2 FORTERIA_PORT=18094 FORTERIA_DISABLED_PORT=18095 \
FORTERIA_E2E_RUN_ID=<tracked-run> ./scripts/stage3b-e2e.sh
```

Runner создаёт уникально именованные production containers/volumes для `signup_enabled=true` и отдельный signup-disabled home target. Он записывает sanitized `docker-environment.txt`, проверяет OCI revision и real readiness, создаёт `epd/agents/adapters`, siblings, private resources и pagination groups, выполняет системный Git clone/push через Workhorse/Gitaly и запускает `web/playwright.stage3b.config.ts`.

API matrix проверяет path-aware detail, ordered ancestors, direct/lazy children, descendant search, safe counts, stable name sort/pagination, sibling isolation, private hiding, repository-only PAT denial, role-aware project creation, last-Owner protection, trusted external URL и arbitrary ref rejection. Пять browser tests для каждой locale проверяют создание project/subgroup, preselected namespace, multi-level expand/cache, latest-request-wins, breadcrumbs/back/reload/rename, self-leave, mobile drawer/focus и home centering при одной или двух кнопках.

Evidence сохраняется в `.cache/stage3b-e2e-<run>/`, включая `home-{1440,375}-{ru,en}.png` и остальные required screenshots. Previous smoke/failure evidence не используется как release result. Release-candidate `forteria:0.4.2` собирается только из `git archive` итогового HEAD; Stage 3B marker не устанавливается автоматически.


## Stage 3C Menu и RU/EN UI

Актуальный candidate — `forteria:0.4.2`. Он сохраняет migrations и repository model предыдущих releases; upgrade Stage 2/Stage 3/Stage 3B выполняется тем же `scripts/stage2-upgrade-e2e.sh` с `FORTERIA_IMAGE=forteria:0.4.2`. Locale preference не участвует в migrations, backup/restore и PostgreSQL data ownership.

```bash
FORTERIA_IMAGE=forteria:0.4.2 FORTERIA_PORT=18110 \
FORTERIA_E2E_RUN_ID=<tracked-run> ./scripts/stage3c-e2e.sh
```

Runner создаёт один owned production container с `signup_enabled=true`, fixture через реальные API/Gitaly/Workhorse и системный Git. Перед каждым RU/EN browser run сверяет фактические image ID и OCI revision. Standard browser и Stage 3C Menu/language/full-flow/responsive suites выполняются отдельно для `ru` и `en` на том же candidate/container. Сохраняются Menu и language screenshots на 1281×688, console/missing-key evidence и responsive measurements. После завершения owned container/volumes удаляются по точным run-ID именам; failure evidence остаётся в `.cache/stage3c-e2e-<run>/`.

Для Stage 3 и Stage 3B runners browser suites также параметризованы `FORTERIA_LOCALE=ru|en`; каждый runner выполняет оба полных набора последовательно, восстанавливая свои mutated fixtures между locales без пересборки image.
