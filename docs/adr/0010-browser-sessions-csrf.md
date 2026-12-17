# ADR 0010: Browser sessions и CSRF

Статус: принято. Дата: 2026-12-15.

Browser authentication использует отдельный opaque credential `forteria_session_` с 256 битами из `crypto/rand`. Cookie называется `forteria_session`, содержит исходный credential только при создании сессии; PostgreSQL хранит SHA-256 digest. JWT и browser session data в localStorage не используются. Login создаёт новую session row и новый credential; logout revokes только текущую session. Absolute expiration, revocation и periodic cleanup проверяются на каждом новом request.

Cookie имеет `Path=/`, `HttpOnly`, `SameSite=Lax`; `Secure` обязателен в production. `FORTERIA_ENV=development` явно разрешает local HTTP без `Secure`; production config отклоняет его отключение. Git HTTP и internal service API не принимают browser cookie.

CSRF токен также содержит 256 бит случайности, а в БД сохраняется только SHA-256 digest. Anonymous `GET /auth/csrf` создаёт отдельную pre-auth session без user identity, устанавливает `forteria_pre_auth_session` и возвращает связанный токен в JSON с `Cache-Control: no-store`. Pre-auth credential и CSRF digest имеют 30-minute expiration и попадают в общий cleanup. Login/register атомарно проверяют и одноразово отзывают связку pre-auth cookie + `X-CSRF-Token`; отсутствие, несоответствие или повторное использование даёт 403 без authenticated session. После успешной аутентификации создаются новая authenticated session и новый CSRF secret, а pre-auth cookie удаляется.

Authenticated `GET /auth/csrf` ротирует токен текущей session; login/register возвращают новый authenticated token вместе с user DTO. Vue хранит токены только в памяти, получает pre-auth CSRF перед каждой попыткой login/register и отправляет `X-CSRF-Token` без automatic retry. Все mutating cookie-authenticated endpoints, включая logout, требуют constant-time digest comparison. PAT-authenticated requests не требуют browser CSRF и не принимают pre-auth credential как authenticated identity.

Отсутствующая/revoked/expired session и несовпавший CSRF digest остаются invalid credentials с прежним 403. Неожиданный сбой session store при CSRF verification возвращает отдельный internal error и generic HTTP 503, не выполняя resource mutation. Structured log содержит request ID, operation и ограниченную классификацию (`SQLSTATE`, driver/network/timeout) без credentials, Cookie, SQL или bind values. Mutating requests автоматически не повторяются.

Passwords хешируются Argon2id (`m=65536 KiB`, `t=3`, `p=2`, 16-byte random salt, 32-byte key) и сохраняются полным standard encoded hash. Verification использует constant-time comparison и dummy hash для отсутствующего аккаунта. Базовый login throttle находится в памяти одного Go process: пять ошибок по паре remote address/login вызывают блокировку на одну минуту. Redis и дополнительный сервис не добавляются.
