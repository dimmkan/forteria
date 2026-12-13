# ADR 0006: Иерархические namespaces и группы

Статус: принято. Дата: 2026-12-13.

Groups используют adjacency list `parent_id`, а также `path`, `full_path`, `depth` и configurable max depth. Personal namespaces не могут быть parent для группы. PostgreSQL recursive CTE применяется для ancestors/descendants, effective roles и rename.

Constraints:

- уникальность `path` среди siblings и глобальная уникальность `full_path`;
- запрет циклов, неподходящих parent types и превышения depth;
- visibility потомка не менее ограничена, чем у каждого предка;
- роли наследуются сверху вниз и никогда между siblings;
- переименование корня атомарно в одной транзакции: блокировка иерархии, recursive CTE, обновление `full_path` потомков, uniqueness checks;
- repository physical paths не меняются;
- удаление непустой группы запрещено: сначала удалены projects и subgroups;
- перемещение непустых групп между родителями исключено из MVP.

Индексы поддерживают `(parent_id, path)`, `full_path` и membership lookups. Rename конфликты завершают всю транзакцию без частичного результата.
