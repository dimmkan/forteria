# Upstream baseline

Дата проверки: 2026-12-14. Baseline неизменен в течение этапов 0–1.

## Зафиксированные версии

| Компонент | Version / tag | Commit SHA | Официальный источник |
|---|---|---|---|
| GitLab CE source baseline | `19.6.3`, `v19.6.3-ee` | `5e8e02f03af224a43eed31863090aaccd3086c44` | [защищённый tag и commit API](https://gitlab.com/api/v4/projects/gitlab-org%2Fgitlab/repository/tags/v19.6.3-ee), [commit](https://gitlab.com/gitlab-org/gitlab/-/commit/5e8e02f03af224a43eed31863090aaccd3086c44) |
| Gitaly | `19.6.3`, `v19.6.3` | `4db0741a3c6c58a8fd81b94d8f503529a403f9e4` | [защищённый tag и commit API](https://gitlab.com/api/v4/projects/gitlab-org%2Fgitaly/repository/tags/v19.6.3), [commit](https://gitlab.com/gitlab-org/gitaly/-/commit/4db0741a3c6c58a8fd81b94d8f503529a403f9e4) |
| GitLab Workhorse | `19.6.3`, `v19.6.3-ee` | `5e8e02f03af224a43eed31863090aaccd3086c44` | `workhorse/VERSION` и `workhorse/go.mod` в GitLab tag выше |
| Official CE binary artifact source | `19.6.3-ce.0` | manifest `sha256:e77539eb7fdda954ae9abee29c893656b3e9978e123765bab4c409e742a1bc1e` | [Docker Hub tag API](https://registry.hub.docker.com/v2/repositories/gitlab/gitlab-ce/tags/19.6.3-ce.0) |

`19.6.3` — последний stable patch актуального minor baseline на дату проверки: список официальных protected tags показывает выпуск 2026-12-08; `main`/`master`, RC и nightly не используются. Суффикс `-ee` обозначает единый GitLab source repository и не разрешает перенос EE-only кода. CE-совместимая часть определяется корневым `LICENSE`, а не суффиксом тега. Workhorse находится внутри того же GitLab tag, поэтому его commit совпадает с GitLab. Gitaly имеет отдельный репозиторий и одноимённый patch tag. Для упаковки из официального CE OCI artifact копируются только `gitaly`, `gitlab-workhorse` и необходимая `libiconv`; Rails и GitLab Control Plane в Forteria image не включаются.

Версии toolchain baseline: Go `1.26.0` (Gitaly; Workhorse требует минимум `1.25.10`), Node.js `22.23.1` (`.nvmrc`), `@gitlab/ui` `140.0.2`, `@gitlab/fonts` `^1.3.1`.

## Локальные источники

Полный GitLab archive точного tag и sparse Gitaly checkout расположены в `.cache/upstream/`, Pajamas package — в `.cache/pajamas/`. `.cache/` исключён из Git. Официальный archive URL: `https://gitlab.com/api/v4/projects/gitlab-org%2Fgitlab/repository/archive.tar.gz?sha=v19.6.3-ee`.

Go client не описывается собственными proto: `go.mod` фиксирует `gitlab.com/gitlab-org/gitaly/v19 v19.6.3`, а `go.sum` — его checksum. Используются официальные generated definitions `proto/go/gitalypb/*.pb.go` из этого module, соответствующие `proto/*.proto` pinned checkout. Воспроизводимая установка client выполняется `go mod download` в Docker build.

## Лицензионные границы

Проверены GitLab `LICENSE`, `ee/LICENSE` и Gitaly `LICENSE` выбранных тегов.

- Можно изучать и адаптировать с сохранением MIT notice файлы вне `ee/`, `domains/*/ee/` и `jh/`, включая `app/`, `lib/`, `config/`, `workhorse/` и Gitaly вне `ee/`. Client-side JavaScript также MIT Expat. При переносе существенных частей добавляются исходные copyright/license notices.
- `doc/` лицензирован CC BY-SA 4.0; архитектурные документы Forteria написаны заново по фактам интерфейсов и не копируют upstream документацию.
- `ee/`, `domains/*/ee/`, `jh/` и их функции не переносятся. Совпадающие пути с `ee/` префиксом запрещены даже при наличии CE аналога.
- Сторонние компоненты сохраняют собственные лицензии. Название, логотип и товарные знаки GitLab не становятся брендом Forteria.
- Ниже перечислены пути для исследования; разрешение на адаптацию ограничено правилами выше и проверкой вложенных license files при фактическом копировании.

## Подтверждённые Gitaly RPC

Все пути относительно `gitlab-org/gitaly` tag `v19.6.3`.

| Область | Точный контракт и source path |
|---|---|
| Создание | `RepositoryService.CreateRepository` — `proto/repository.proto`; request `CreateRepositoryRequest` там же; реализация `internal/gitaly/service/repository/create_repository.go` |
| Существование | `RepositoryService.RepositoryExists` — `proto/repository.proto`, `internal/gitaly/service/repository/repository_exists.go`; отсутствующий repository возвращает `exists=false` |
| Удаление | `RepositoryService.RemoveRepository` (не `DeleteRepository`) — `proto/repository.proto`, `internal/gitaly/service/repository/remove.go`; RPC перемещает repository во временное removed-имя |
| Repository identity | `Repository.storage_name`, `relative_path`, `gl_repository`, `gl_project_path` — `proto/shared.proto` |
| Refs/default branch | `RefService.FindDefaultBranchName`, `FindLocalBranches`, `FindAllTags` — `proto/ref.proto`, `internal/gitaly/service/ref/`; Forteria использует commit DTO из branch/tag responses |
| Tree и file resolution | `CommitService.GetTreeEntries`, `CommitService.TreeEntry` — `proto/commit.proto`, `internal/gitaly/service/commit/get_tree_entries.go`, `tree_entry.go`; file lookup читает максимум 1 байт для metadata, затем открывает blob stream |
| Blobs | `BlobService.GetBlob` — `proto/blob.proto`, `internal/gitaly/service/blob/get_blob.go` |
| Commits | `CommitService.ListCommits`, `FindCommit` — `proto/commit.proto`, `internal/gitaly/service/commit/list_commits.go`, `find_commit.go` |
| Smart HTTP refs | `SmartHTTPService.InfoRefsUploadPack`, `InfoRefsReceivePack` — `proto/smarthttp.proto` |
| Upload-pack | `PostUploadPackWithSidechannel` — `proto/smarthttp.proto`, `internal/gitaly/service/smarthttp/upload_pack.go`; pack data идёт через sidechannel |
| Receive-pack | `PostReceivePack` client/server streams — `proto/smarthttp.proto`, `internal/gitaly/service/smarthttp/receive_pack.go` |
| Push fields | Первое `PostReceivePackRequest`: `repository`, `gl_id`, `gl_repository`, `gl_username`, `git_protocol`, `git_config_options`; последующие сообщения содержат `data` — `proto/smarthttp.proto` |

Поведение границ реализации: `RepositoryExists` возвращает `exists=false` для missing/invalid repository (`internal/gitaly/service/repository/repository_exists.go`); `FindCommit` допускает empty response (`proto/commit.proto`, `internal/gitaly/service/commit/find_commit.go`); default branch читается из HEAD (`internal/gitaly/service/ref/find_default_branch_name.go`). `GetTreeEntries` отклоняет empty path (`internal/gitaly/service/commit/get_tree_entries.go`), а root обозначается `.` и нормализуется сервером; GitLab подставляет `.` для blank path в `lib/gitlab/gitaly_client/commit_service.rb` из GitLab tag `v19.6.3-ee`. Пустой repository даёт пустые collections, missing ref/path/SHA — 404. Pre-authorization разделяет 401/403/404 по GitLab controller contract. Go lifecycle использует 20-second RPC deadline, read/stream handlers — request context; Workhorse передаёт client cancellation в SmartHTTP handlers (`workhorse/internal/git/git-http.go`, `info-refs.go`, `upload-pack.go`, `receive-pack.go`). Raw blob завершается при client disconnect без pack/blob buffering.

## Workhorse authorization и metadata

Пути относительно GitLab tag `v19.6.3-ee`.

- Маршруты и handlers: `workhorse/internal/git/git-http.go`, `info-refs.go`, `upload-pack.go`, `receive-pack.go`.
- Pre-authorization повторяет исходные method/path/query к Control Plane и принимает успешный JSON только с content type `application/vnd.gitlab-workhorse+json`: `workhorse/internal/api/api.go` (`ResponseContentType`, `PreAuthorize`, `PreAuthorizeHandler`).
- Response fields: `GL_ID`, `GL_USERNAME`, `GL_REPOSITORY`, `ProjectID`, `RootNamespaceID`, `GitConfigOptions`, `GitalyServer`, `Repository`, `ShowAllRefs`, `NeedAudit`. `GitalyServer`: `address`, `token`, `call_metadata`; source `workhorse/internal/api/api.go`.
- Workhorse подписывает internal request HS256 JWT, header `Gitlab-Workhorse-Api-Request`, issuer `gitlab-workhorse`, `iat`; также отправляет `Gitlab-Workhorse`: `workhorse/internal/secret/jwt.go`, `roundtripper.go`, `secret.go`. Secret file — base64 ровно 32 байт.
- Gitaly auth token передаётся через per-RPC credentials; allowlist metadata: `user_id`, `username`, `remote_ip`, `client_name` (преобразуется в `x-gitlab-client-name`), `gitaly-feature-*`, correlation `x-gitlab-correlation-id`: `workhorse/internal/gitaly/gitaly.go`. `X-Gitaly-Correlation-Id` обрабатывается в `workhorse/internal/git/git-http.go`.
- Потоковая передача SmartHTTP и sidechannel: `workhorse/internal/gitaly/smarthttp.go`.

## Gitaly hooks и application internal API

- Gitaly `[gitlab]` config содержит `url` и `secret_file`; внутренний API вызывается по `/api/v4/internal/*`: `gitaly/config.toml.example`, `internal/gitaly/service/hook/pre_receive.go`, `post_receive.go`.
- Точные HTTP DTO: `allowedRequest`, `allowedResponse`, `preReceiveResponse`, `postReceiveResponse` — `internal/gitlab/http_client.go`; поля actor — `internal/gitlab/client.go`; JWT issuer/TTL/header — `internal/gitlab/client/gitlabnet.go`.
- `/api/v4/internal/allowed` выполняет повторную проверку изменений; `/pre_receive`, `/post_receive` — callbacks. Rails-контракт: `lib/api/internal/base.rb` (namespace `internal`). Для upload-pack callbacks не требуются; receive-pack использует все три.
- Аутентификация Gitaly callbacks — `Gitlab-Shell-Api-Request`, проверка `Gitlab::Shell.verify_api_request`: `lib/gitlab/shell.rb`, `lib/api/helpers.rb`.
- Для HTTP pre-authorization используется GitLab controller contract `app/controllers/repositories/git_http_controller.rb` и request spec `spec/requests/repositories/git_http_controller_spec.rb`; Workhorse вызывает исходный Git URL, а не придуманный standalone endpoint.
- В integration spike обязательно проверить полный request JSON каждого callback и минимальный Forteria response по этим source/spec. Эндпоинты на этапе 0 не публикуются.

## MVP REST v4 source map

| Область | Baseline sources |
|---|---|
| Пользователи и PAT | `lib/api/users.rb`, `doc/api/users.md`, `doc/api/personal_access_tokens.md` |
| Namespaces | `lib/api/namespaces.rb`, `doc/api/namespaces.md` |
| Группы и подгруппы | `lib/api/groups.rb`, `lib/api/entities/group.rb`, `doc/api/groups.md` |
| Проекты | `lib/api/projects.rb`, `lib/api/entities/project.rb`, `doc/api/projects.md` |
| Members/roles | `lib/api/members.rb`, `lib/api/group_members.rb`, `lib/api/project_members.rb`, `doc/api/members.md` |
| Branches/tags | `lib/api/branches.rb`, `lib/api/tags.rb`, `doc/api/branches.md`, `doc/api/tags.md` |
| Tree/files | `lib/api/repositories.rb`, `lib/api/files.rb`, `lib/api/entities/tree_object.rb`, `doc/api/repositories.md`, `doc/api/repository_files.md` |
| Commits | `lib/api/commits.rb`, `doc/api/commits.md` |
| Version/health | `lib/api/version.rb`, `lib/api/metadata.rb`; Forteria technical `/health/*` документируется отдельно |

На этапе 1 реализованы перечисленные в `docs/COMPATIBILITY.md` repository read endpoints и Git HTTP/internal flows. Остальные API имеют статус planned. DTO, pagination, errors и permissions сверены по каждому реализованному файлу; полная API v4 совместимость не заявляется.

## Visual source map

- Design tokens: `package.json` (`@gitlab/ui` `140.0.2`), package `src/tokens/build/css/tokens.css`, `src/tokens/build/scss/_tokens.scss`.
- Typography/layout: `app/assets/stylesheets/framework/variables.scss`, `framework/layout.scss`, `framework/typography.scss`, `root.scss`.
- Controls: `app/assets/stylesheets/framework/buttons.scss`, `forms.scss`, `flash.scss`; Pajamas `src/components/base/button/button.vue`, `button.scss`, alert/loading components.
- AppShell: `app/assets/javascripts/super_sidebar/components/super_sidebar.vue`, `super_topbar.vue`, `sidebar_menu.vue`, `app/assets/stylesheets/framework/super_sidebar.scss`, `super_topbar.scss`, `header.scss`.
- Group screens: `app/views/groups/`, `app/assets/javascripts/groups/`, `pages/groups/new/`.
- Project/repository: `app/views/projects/tree/`, `app/views/projects/blob/`, `app/views/projects/commits/`, `app/views/projects/commit/`, `app/assets/javascripts/repository/`, `projects/commits/`, `projects/commit/`.
- Settings: `app/views/groups/settings/`, `app/views/projects/settings/`, `app/views/profiles/`, `app/assets/javascripts/groups/settings/`, `projects/settings/`.

Неизвестных контрактов, блокирующих этап 0, после проверки перечисленных источников не осталось. Точные runtime DTO callbacks и REST принадлежат следующим вертикальным этапам и здесь не реализуются.


## Stage 2 auth, namespace и permission contracts

Проверка выполнена по локальному archive GitLab `5e8e02f03af224a43eed31863090aaccd3086c44`; baseline не изменён.

- Sign-up/sign-in/logout: `app/controllers/registrations_controller.rb`, `sessions_controller.rb`, `application_controller.rb`. Sign-up проверяет `allow_signup` и применяет rate limit; login/logout — Devise controllers, logout удаляет cookies; controller включает CSRF `protect_from_forgery`. Forteria-specific JSON routes не копируют Devise session storage, а реализуют ADR 0010.
- Username/path: `app/models/user.rb`, `app/models/namespace.rb`, `lib/gitlab/path_regex.rb`, `app/models/concerns/case_sensitivity.rb`. Namespace path допускает ASCII letters/digits/`_`/`-`/`.`, запрещает `-` в начале, `.`, `.git`, `.atom` в конце и reserved top-level routes. Новые namespace paths имеют длину 2–255. Uniqueness проверяется case-insensitively. Forteria сохраняет legacy stage-1 rows, но применяет эти правила новых writes.
- Hierarchy/visibility: `app/models/namespace.rb` (`NUMBER_OF_ANCESTORS_ALLOWED=20`, parent validation), `app/models/group.rb` (`visibility_level_allowed_by_parent`, projects/subgroups checks), `app/models/project.rb` (`visibility_level_allowed_by_namespace`). Child visibility не менее restrictive, чем parent.
- Groups API и operations: `lib/api/groups.rb`, `app/services/groups/create_service.rb`, `app/policies/group_policy.rb`. Create принимает `parent_id`; creator получает Owner. Default subgroup creation level — Owner (`lib/gitlab/access.rb`); group update/delete требуют Owner policy. Forteria delete ограничен empty groups и не реализует delayed deletion.
- Roles и repository: `lib/gitlab/access.rb`, `config/authz/roles/guest.yml`, `reporter.yml`, `developer.yml`, `maintainer.yml`, `owner.yml`. Guest не имеет `download_code`; Reporter имеет `download_code`; Developer добавляет `push_code`.
- Owner rules: `app/models/members/group_member.rb`, `project_member.rb`, `app/models/member.rb`, `app/services/members/base_service.rb`, `creator_service.rb`, `update_service.rb`, `destroy_service.rb`. Owner входит в `Gitlab::Access.all_values` для groups и projects; project Owner management требует `manage_owners`. Last-owner policy защищает top-level direct Owner и учитывает hierarchy для subgroup; removal/demotion выполняется под lock.
- Membership inheritance: `app/models/member.rb`, `app/models/group.rb` (`max_member_access_for_user`, `members_with_parents`), `app/models/members/members/members_with_parents.rb`. Effective access — maximum direct/ancestor memberships, не sibling memberships.
- Private resources: `app/policies/group_policy.rb`, `project_policy.rb`, `app/controllers/repositories/git_http_controller.rb`, `lib/gitlab/git_access.rb`, `spec/requests/repositories/git_http_controller_spec.rb`. Unauthorized private resources скрываются как not found; Git authentication challenge использует 401, авторизованный actor без access получает not found, а insufficient repository capability — forbidden.

Отложено: email confirmation/reset/2FA/OAuth/LDAP/invitations, remember-me, admin approvals, group shares/invited groups, group transfer, redirects после rename и delayed deletion. Они не заявляются как совместимые в stage 2.

## Stage 3 project и repository UI contracts

Проверка выполнена по локальному archive GitLab `5e8e02f03af224a43eed31863090aaccd3086c44`; baseline остаётся `19.6.3`.

- Project list/show/update/delete: `lib/api/projects.rb` (collection filters/pagination, строки 461–484; show 624–653; update 758–819; delete 945–965), `lib/api/entities/project.rb`, `app/finders/projects_finder.rb`. Anonymous list/show ограничены public, internal требует authenticated actor, private требует membership. Search сопоставляет name/path/description без учёта регистра; Forteria поддерживает только этот filter и offset pagination, без остальных collection filters.
- Settings roles: `config/authz/roles/maintainer.yml` (`admin_project`, `rename_project`, `view_edit_page`), `config/authz/roles/owner.yml` (`change_visibility_level`, `remove_project`), `app/policies/project_policy.rb`. Name/description/path update требует Maintainer+, visibility/delete — Owner. `app/models/project.rb` (`visibility_level_allowed_by_namespace`) запрещает visibility менее restrictive, чем namespace.
- Project routes: `config/routes/project.rb` (`*namespace_id/:project_id` и scope `-`), `config/routes/repository.rb` (`tree/*id`, `blob/*id`, `commits/*id`), controllers `app/controllers/projects/tree_controller.rb`, `blob_controller.rb`, `commits_controller.rb`, `commit_controller.rb`. Поддерживаемые Forteria routes: project root, `/-/tree`, `/-/blob`, `/-/commits`, `/-/commit`, `/-/settings/general`; остальные project routes не публикуются.
- Ref switching: `app/assets/javascripts/repository/utils/ref_switcher_utils.js`, `utils/ref_type.js`, `mixins/get_ref.js`. Fully-qualified `refs/heads/*`/`refs/tags/*` преобразуются в short ref + `ref_type=heads|tags`. Forteria выбирает longest matching real ref, а query `ref_type` сохраняет выбор при одинаковых branch/tag именах; без query branch имеет приоритет. REST дополнительно принимает `ref_type=branch|tag`. Commit revision допускается только как полный 40-hex SHA для tree/blob/commits/commit summary; abbreviated SHA не поддерживается. Short branch/tag names сопоставляются с реальными refs через все pagination pages. В Gitaly queries передаются только canonical `refs/heads/*`, `refs/tags/*` или полный SHA; произвольные namespaces/root refs/revision operators отклоняются с безопасным 404.
- Tree/README/blob: `app/assets/javascripts/repository/pages/tree.vue`, `components/tree_content.vue`, `components/table/`, `utils/readme.js`, `app/views/projects/blob/show.html.haml`, `app/assets/javascripts/blob/`. Root README определяется из реального tree. Forteria preview ограничен 1 MiB, binary/large blob получает explicit state и raw download; raw остаётся streaming и получает attachment/nosniff semantics. Repository HTML/SVG/script не выполняется в origin.
- Empty repository и clone: `app/views/projects/empty.html.haml`, `_empty_git_instructions.html.haml`, `app/assets/javascripts/repository/components/code_dropdown/code_dropdown_clone_item.vue`. Публикуется только HTTP URL без credentials; SSH, Web IDE, upload и другие нереализованные controls скрыты.
- Commits: `app/assets/javascripts/projects/commits/components/commit_list_app.vue`, `projects/commit/`, `app/views/projects/commits/show.html.haml`, `commit/show.html.haml`, `lib/api/commits.rb`, `lib/api/entities/commit.rb`. List использует short SHA/title/author/date и pagination; summary — full message/SHA, author/committer и parents. Diff/stats/comments не добавляются.
- Markdown безопасность: baseline rendering и sanitization исследованы в `app/assets/javascripts/blob/`, `lib/gitlab/markdown_cache.rb`, `lib/banzai/`. Forteria не переносит pipeline целиком: поддерживает собственный ограниченный VNode subset headings/paragraphs/lists/quotes/code/emphasis/links/images без raw HTML. URL ограничены safe HTTP(S), relative project blob/tree/raw routes; активные `javascript:`, `data:` и repository raw HTML запрещены.

Project rename сохраняет numeric project ID и immutable `repositories.relative_path`, обновляет только PostgreSQL logical path и URLs, не вызывает Gitaly move и не создаёт redirects. Delete использует существующий synchronous ready/deleting/deleted lifecycle и tombstone; delayed deletion/restore из CE не заявляются.

## Stage 3B group и contextual UI contracts

Проверка выполнена по локальному archive `gitlab-v19.6.3-ee-5e8e02f03af224a43eed31863090aaccd3086c44`; tag и SHA не изменены. Исследуются и адаптируются только CE/MIT пути вне `ee/`, `domains/*/ee/` и `jh/`.

- Global shell и responsive navigation: `app/assets/javascripts/super_sidebar/components/super_sidebar.vue`, `super_topbar.vue`, `super_sidebar_toggle.vue`, `user_menu.vue`, `sidebar_menu.vue`, `app/assets/stylesheets/framework/super_sidebar.scss`, `super_topbar.scss`. CE drawer применяет focus trap, Escape и overlay; Forteria сохраняет это поведение, desktop collapse и собственный logo, скрывая неработающие search/notifications/TODO.
- Group identity/actions: `app/views/groups/_home_panel.html.haml`, `_home_panel_actions.html.haml`, `_more_actions_dropdown.html.haml`, `_sidebar.html.haml`. Create subgroup и Create project расположены в общей action group; project creation получает `namespace_id`. Forteria добавляет copy ID и использует существующий direct membership delete для self-leave с last-Owner protection.
- Unified list: `app/assets/javascripts/groups/show/components/app.vue`, `constants.js`, `routes.js`, `graphql/resolvers.js`, `graphql/queries/subgroups_and_projects.query.graphql`; `app/assets/javascripts/vue_shared/components/nested_groups_projects_list/nested_groups_projects_list.vue`, `nested_groups_projects_list_item.vue`, `formatter.js`; `app/assets/javascripts/groups_projects/components/{tabs_with_list,tab_view,filtered_search_and_sort}.vue`. Initial/expand загружают direct children; expand использует `parent_id`; offset pagination и name sort сохранены.
- Server children behavior: `app/controllers/groups/children_controller.rb`, `app/finders/group_descendants_finder.rb`, `app/serializers/group_child_entity.rb`. CE search ищет descendants и добавляет ancestors уже ограниченной страницы. Forteria REST endpoint повторяет это bounded поведение: `X-Total` относится только к matches, ancestors не меняют pagination и не раскрывают недоступные private nodes.
- Breadcrumbs: `app/helpers/breadcrumbs_helper.rb`, `app/assets/javascripts/super_sidebar/super_sidebar_breadcrumbs.js`, `app/assets/javascripts/repository/components/header_area/breadcrumbs.vue`, `app/assets/javascripts/lib/utils/url_utility.js`. Каждый namespace/directory segment остаётся отдельной ссылкой; repository links сохраняют canonical ref и `ref_type`, path segments кодируются однократно.
- Group/project creation: `app/assets/javascripts/pages/groups/new/`, `app/assets/javascripts/projects/new_v2/`, `app/views/groups/new.html.haml`, `app/views/projects/new.html.haml`. Parent/namespace selector предвыбран из явного query, backend повторно применяет effective role.

Shared/archived/inactive tabs, group transfer/shares, Issues, Merge Requests, CI/CD, star/fork, notifications и прочие нереализованные controls не добавляются. Этап 4 не входит в Stage 3B.

## Stage 3C global Menu и localization contracts

Проверка выполнена по тому же локальному archive `gitlab-v19.6.3-ee-5e8e02f03af224a43eed31863090aaccd3086c44`; pinned SHA и binary inputs не изменены.

- Hamburger control и accessibility: `app/assets/javascripts/super_sidebar/components/super_sidebar_toggle.vue`, `super_topbar.vue`, `super_sidebar.vue`, `user_menu.vue`; Forteria использует disclosure + nav для обычных global links и не переносит ARIA `menu` keyboard model.
- Responsive/focus behavior: `app/assets/stylesheets/framework/super_sidebar.scss`, `super_topbar.scss`; Forteria разделяет global Menu и существующий contextual drawer.
- Locale catalogs и plural/date behavior реализованы через `vue-i18n` `11.5.2` и `Intl`; пользовательский locale preference хранится только в browser `localStorage`, без переноса GitLab account locale API или database schema.
