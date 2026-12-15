# ADR 0006: Иерархические namespaces и группы

Статус: принято. Дата: 2026-12-13; уточнено для этапа 2: 2026-12-15.

Groups используют adjacency list `parent_id`, а также `path`, `full_path`, `depth` и configurable max depth. Personal namespaces не могут быть parent для группы. PostgreSQL recursive CTE применяется для ancestors/descendants, effective roles и rename.

Constraints:

- уникальность `lower(path)` среди siblings и глобальная уникальность `lower(full_path)`;
- personal namespace — только root, group children допустимы только у group;
- запрет self-parenting и cycles; parent moves в этапе 2 отсутствуют, поэтому новые циклы через API невозможны;
- `depth = parent.depth + 1`, максимум 20 ancestors согласно GitLab `Namespace::NUMBER_OF_ANCESTORS_ALLOWED`;
- visibility потомка не менее ограничена, чем у каждого предка;
- роли наследуются сверху вниз и никогда между siblings;
- переименование атомарно в одной транзакции: recursive CTE обновляет target и все descendant `full_path`;
- repository physical paths не меняются;
- удаление непустой группы запрещено: сначала удалены projects и subgroups;
- перемещение групп между родителями исключено из MVP.

Все namespace-creating/rename/delete operations, включая регистрацию и project creation, используют общий PostgreSQL transaction-scoped advisory lock `741852964`. Это сериализует проверки parent/depth/visibility/reserved path и unique indexes, предотвращая concurrent create/rename races и частичные результаты. Пока группы нельзя перемещать, глобальная сериализация выбрана вместо сложного порядка root locks; производительность массовых concurrent namespace mutations будет пересмотрена при появлении transfer.

Rename не создаёт redirect: прежний logical URL перестаёт работать, новый path разрешается к тому же canonical project ID и immutable repository `relative_path`. Индексы поддерживают `(parent_id, lower(path))`, `lower(full_path)` и membership lookups.
