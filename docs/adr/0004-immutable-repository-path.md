# ADR 0004: Immutable repository path

Статус: принято. Дата: 2026-12-13.

`repository.relative_path` генерируется из неизменяемого internal repository/project identity и не зависит от namespace или project path. После создания он не меняется при rename/transfer логических paths. Все RPC разрешают repository через canonical project ID и PostgreSQL; пользовательский URL path не является trusted disk path.

Этап 1 использует схему `@forteria/<32 lowercase hex>.git`: 128 бит из `crypto/rand`, storage `default`. Логический Git URL остаётся `<username>/<project>.git`; physical path возвращается Workhorse только после PostgreSQL lookup и permission check. Tombstone сохраняет тот же generated path и запрещает его повторное использование.

Это устраняет физические rename operations и снижает риск path traversal/IDOR. `storage_name=default` и `relative_path` передаются Gitaly в `Repository`. Исторический tombstone сохраняет identity до завершения deletion/recovery и не позволяет преждевременно переиспользовать path.
