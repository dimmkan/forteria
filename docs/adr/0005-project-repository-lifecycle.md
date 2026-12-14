# ADR 0005: Project/repository lifecycle

Статус: принято. Дата: 2026-12-13.

Project/repository использует состояния `creating`, `ready`, `failed`, `deleting`, `deleted`. PostgreSQL transition выполняется до/после идемпотентной Gitaly operation через compare-and-set. Не предполагается общая ACID-транзакция PostgreSQL и Gitaly.

Create: сохранить `creating` и immutable path → `CreateRepository` → `ready` или `failed`. Delete: `deleting` → `RemoveRepository`; отсутствие repository считается уже достигнутым результатом → `deleted`. Ошибки сохраняют восстановимое состояние и безопасный код, без секретов. Worker reconciliation повторяет незавершённые операции с timeout/backoff. Пользовательский rename не меняет physical path.

Реализация этапа 1 хранит `operation_id`, `operation_kind`, `operation_started_at`, `operation_attempts` и `last_error_code`. PostgreSQL advisory lock и compare-and-set исключают двойной transition. Перед create reconciliation вызывает `RepositoryExists` и создаёт только отсутствующий repository. `Unavailable`, `DeadlineExceeded` и `Canceled` оставляют `creating`/`deleting` для повторной попытки; определённая ошибка create переводит в `failed`. Удаление продолжается только для `state=deleting` вместе с `operation_kind=delete` и совпадающим `operation_id`; stale status сам по себе не является основанием для удаления. Повторный delete tombstone и повторный create ready являются no-op; create tombstone не пересоздаёт repository на прежнем path. Server запускает reconciliation при старте и каждые 5 секунд, `forteriactl repositories reconcile` запускает его вручную.

Если CLI и reconciliation одновременно завершают одну operation, нулевой compare-and-set считается успехом только при совпадении `operation_id` и уже достигнутого ожидаемого terminal state. Это делает параллельное завершение идемпотентным без принятия чужого transition.
