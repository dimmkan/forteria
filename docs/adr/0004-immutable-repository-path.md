# ADR 0004: Immutable repository path

Статус: принято. Дата: 2026-12-13.

`repository.relative_path` генерируется из неизменяемого internal repository/project identity и не зависит от namespace или project path. После создания он не меняется при rename/transfer логических paths. Все RPC разрешают repository через canonical project ID и PostgreSQL; пользовательский URL path не является trusted disk path.

Это устраняет физические rename operations и снижает риск path traversal/IDOR. `storage_name=default` и `relative_path` передаются Gitaly в `Repository`. Исторический tombstone сохраняет identity до завершения deletion/recovery и не позволяет преждевременно переиспользовать path.
