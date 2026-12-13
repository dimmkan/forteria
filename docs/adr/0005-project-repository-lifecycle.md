# ADR 0005: Project/repository lifecycle

Статус: принято. Дата: 2026-12-13.

Project/repository использует состояния `creating`, `ready`, `failed`, `deleting`, `deleted`. PostgreSQL transition выполняется до/после идемпотентной Gitaly operation через compare-and-set. Не предполагается общая ACID-транзакция PostgreSQL и Gitaly.

Create: сохранить `creating` и immutable path → `CreateRepository` → `ready` или `failed`. Delete: `deleting` → `RemoveRepository`; отсутствие repository считается уже достигнутым результатом → `deleted`. Ошибки сохраняют восстановимое состояние и безопасный код, без секретов. Worker reconciliation повторяет незавершённые операции с timeout/backoff. Пользовательский rename не меняет physical path.
