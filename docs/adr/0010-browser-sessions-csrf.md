# ADR 0010: Browser sessions и CSRF

Статус: принято. Дата: 2026-12-15.

Browser authentication использует отдельный opaque credential `forteria_session_` с 256 битами из `crypto/rand`. Cookie называется `forteria_session`, содержит исходный credential только при создании сессии; PostgreSQL хранит SHA-256 digest. JWT и browser session data в localStorage не используются. Login создаёт новую session row и новый credential; logout revokes только текущую session. Absolute expiration, revocation и periodic cleanup проверяются на каждом новом request.

Cookie имеет `Path=/`, `HttpOnly`, `SameSite=Lax`; `Secure` обязателен в production. `FORTERIA_ENV=development` явно разрешает local HTTP без `Secure`; production config отклоняет его отключение. Git HTTP и internal service API не принимают browser cookie.

CSRF токен также содержит 256 бит случайности, а в БД сохраняется только SHA-256 digest. `GET /auth/csrf` ротирует токен и возвращает его в JSON; login возвращает первый токен вместе с user DTO. Vue хранит токен только в памяти и отправляет `X-CSRF-Token`. Все mutating cookie-authenticated endpoints требуют constant-time digest comparison. PAT-authenticated requests не требуют browser CSRF. Login/register не требуют предсессионного CSRF, logout обязательно требует.

Passwords хешируются Argon2id (`m=65536 KiB`, `t=3`, `p=2`, 16-byte random salt, 32-byte key) и сохраняются полным standard encoded hash. Verification использует constant-time comparison и dummy hash для отсутствующего аккаунта. Базовый login throttle находится в памяти одного Go process: пять ошибок по паре remote address/login вызывают блокировку на одну минуту. Redis и дополнительный сервис не добавляются.
