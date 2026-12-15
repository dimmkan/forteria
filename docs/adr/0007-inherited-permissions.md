# ADR 0007: Inherited permissions

Статус: принято. Дата: 2026-12-13; уточнено для этапа 2: 2026-12-15.

Все API, UI actions, Git HTTP и internal access checks используют единый Go permission service. Поддерживаются Guest=10, Reporter=20, Developer=30, Maintainer=40 и Owner=50.

Effective role — максимум direct project membership, direct group membership и ancestor group memberships через recursive CTE. Роли sibling groups не смешиваются. Сервис получает canonical actor и project/group IDs, не доверяет роли/path из клиента и выполняет SQL при каждом authorization request. Authorization cache отсутствует, поэтому grant, demotion и revocation видны следующим API, Git HTTP и internal `/allowed` запросам.

Repository matrix этапа 2:

- Guest не получает repository read/write;
- Reporter получает read, но не write;
- Developer, Maintainer и Owner получают read/write;
- public repository доступен anonymous для read; write всегда требует Developer+;
- internal требует аутентифицированного actor для read;
- private repository требует membership для read, а отсутствие membership скрывается как not found.

Group read разрешён public anonymous, internal authenticated и private member. Create subgroup и group administration требуют effective Owner. Group project creation требует Developer+. Group membership management требует Owner; project membership management требует Maintainer, а назначение/изменение Owner — Owner. Для top-level group обязателен direct Owner; для subgroup учитываются Owners self/ancestors. Personal namespace holder не может быть удалён или понижен из Owner своего personal project.

Owner допустим для top-level/subgroup direct memberships и project memberships согласно `Gitlab::Access.all_values` и member services pinned baseline. PAT scopes проверяются отдельно от role: `read_repository` разрешает read, `write_repository` включает read/write. Browser session не авторизует Git HTTP.
