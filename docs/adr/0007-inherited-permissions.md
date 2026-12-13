# ADR 0007: Inherited permissions

Статус: принято. Дата: 2026-12-13.

Все API, UI actions, Git HTTP и internal access checks используют единый Go permission service. Поддерживаются Guest, Reporter, Developer, Maintainer и Owner с baseline-совместимой матрицей capabilities, которая фиксируется тестами при реализации.

Effective role — максимум direct project membership, direct group membership и ancestor group memberships. Роли sibling groups не смешиваются. Анонимный доступ определяется visibility; `internal` требует аутентифицированного пользователя; `private` требует membership. Child visibility не может быть менее ограничена, чем ancestor.

Сервис получает canonical actor и project/group IDs, использует recursive CTE и не доверяет роли/path из клиента. Запрещающие решения проверяются на IDOR и одинаково применяются к read и mutation flows.
