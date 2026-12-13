# ADR 0002: Gitaly как единственный владелец Git-данных

Статус: принято. Дата: 2026-12-13.

Весь доступ к Git objects, refs и repository lifecycle выполняется через official Gitaly RPC baseline `v19.6.3`. Forteria не использует прямой repository filesystem access, go-git или системный Git как замену Gitaly. PostgreSQL хранит canonical project/repository identity и метаданные, но не Git-данные.

Клиентские вызовы имеют deadlines, cancellation, limits и потоковую обработку. Packfiles и большие blobs не буферизуются целиком. Первый storage называется `default`, endpoint — Unix socket с отдельным auth token. Конкретные RPC зафиксированы в `docs/UPSTREAM.md`.
