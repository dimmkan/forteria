# ADR 0001: Go модульный монолит

Статус: принято. Дата: 2026-12-13.

Forteria Control Plane реализуется как один Go binary с внутренними модулями auth, namespaces, groups, projects, permissions, repositories, gitaly, githttp, internalapi, httpapi, database, config и observability. PostgreSQL и Gitaly остаются отдельными infrastructure processes.

Границы модулей выражаются пакетами и явными зависимостями; доменная логика не помещается в HTTP handlers. Worker и CLI используют те же доменные порты. Это сохраняет транзакционность метаданных и простоту all-in-one distribution. Выделение сервисов требует нового ADR и реальной необходимости, а не преждевременной distributed architecture.
