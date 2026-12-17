# Совместимость с GitLab CE

Baseline: GitLab CE source `19.6.3`, см. [UPSTREAM.md](UPSTREAM.md). Матрица описывает только реализованный срез и не заявляет полную совместимость API v4 или UI.

Статусы: `verified` — фактически проверено в unit/integration/browser/E2E; `foundation` — технический контракт реализован, baseline parity ограничен; `planned` — не реализовано.

## API и internal flows

| Endpoint / flow | Baseline source | Статус | Отличия / ограничения | Фактическая проверка |
|---|---|---|---|---|
| `GET /health/live` | Forteria technical contract | verified | Не GitLab API | Go unit + real HTTP + Docker |
| `GET /health/ready` | Forteria technical contract | verified | PostgreSQL/Gitaly/Workhorse statuses | Real dependencies + Docker healthcheck |
| Personal Access Tokens | `doc/api/personal_access_tokens.md` | foundation | Только `forteriactl`; SHA-256 digest, expiration/revocation, repository-only read/write scopes; general API default deny | Real Git + repository reads + negative PAT route/DB matrix |
| Projects create/get/delete | `lib/api/projects.rb` | foundation | `forteriactl` + REST numeric ID/URL-encoded full path; personal/group namespaces; immediate lifecycle delete, без delayed deletion/restore | Real Gitaly/PostgreSQL lifecycle, deterministic concurrent CLI/reconciler create/delete, in-flight create/delete RPC cancellation with advisory-lock/backend cleanup and reconcile, 20 regular + 20 race stress iterations, restart/recreate |
| `GET /api/v4/projects` | `lib/api/projects.rb`, `app/finders/projects_finder.rb` | foundation | `search`, `visibility`, offset `page/per_page` ≤ 50 000; остальные filters/sort/keyset отсутствуют | Go policy tests + real-service visibility/search/pagination matrix |
| `PUT /api/v4/projects/:id` | `lib/api/projects.rb`, `config/authz/roles/{maintainer,owner}.yml` | foundation | Только name/path/description/visibility; Maintainer+ для general, Owner для visibility; no redirects/default_branch/transfer | Real API role/CSRF/collision/rename/Git matrix |
| `GET /projects/:id/repository/branches` | `lib/api/branches.rb`, `lib/api/entities/branch.rb` | foundation | Read only; numeric ID; `page`, `per_page`, `page_token`; без search/sort; `merged/protected` и protection flags фиксированы; relative `web_url` | Real branches/default + pagination bounds |
| `GET /projects/:id/repository/tags` | `lib/api/tags.rb`, `lib/api/entities/tag.rb` | foundation | Read only; без search/sort/version; releases всегда `null`; relative DTO subset | Real lightweight/annotated tag |
| `GET /projects/:id/repository/tree` | `lib/api/repositories.rb`, `lib/api/entities/tree_object.rb` | foundation | `ref`, `path`, `recursive`, bounded legacy/keyset pagination; `with_last_commit` не реализовано | Real E2E: omitted/empty root path, default/explicit ref, recursive, legacy/keyset pages; nested/encoded/Unicode paths; empty root `200 []`; missing path/ref и unauthorized private `404` |
| `GET /projects/:id/repository/files/:file_path/raw` | `lib/api/files.rb` | foundation | `ref` + URL-encoded nested path; streaming; safe attachment/nosniff, inline только raster images; LFS и HEAD отсутствуют | Real raw blob, MIME, missing/traversal paths, byte comparison ≥ 1 000 000 bytes |
| `GET /projects/:id/repository/files/:file_path/metadata` | Forteria UI contract на official `TreeEntry`/`GetBlob` | foundation | Forteria-specific bounded preview ≤ 1 MiB; size/binary/text; не GitLab endpoint | Real text/binary/large/Unicode/XSS fixtures + PAT scope policy |
| `GET /projects/:id/repository/commits` | `lib/api/commits.rb`, `lib/api/entities/commit.rb` | foundation | `ref_name`, bounded pagination; filters/stats/diff/all отсутствуют | Real list + root/second commits |
| `GET /projects/:id/repository/commits/:sha` | `lib/api/commits.rb`, `lib/api/entities/commit.rb` | foundation | Commit summary без stats/diff/comments; relative `web_url` | Real SHA + missing SHA |
| Git HTTP upload/receive pack | `repositories/git_http_controller.rb`, Workhorse sources | verified | Username + PAT; public anonymous read; canonical numeric project identity; personal namespace only | System Git clone/fetch/pull/push, branches/tags, second clone |
| `/api/v4/internal/allowed` | `lib/api/internal/base.rb`, Gitaly `internal/gitlab/http_client.go` | verified | Loopback + `Gitlab-Shell-Api-Request`; повторная membership и canonical relative_path проверка | Real receive-pack + public NGINX 404 |
| `/api/v4/internal/pre_receive` | те же sources | verified | Возвращает только `reference_counter_increased`; reference counters следующих этапов отсутствуют | Real push |
| `/api/v4/internal/post_receive` | те же sources | verified | `reference_counter_decreased` и empty messages; async jobs отсутствуют | Real push |
| `POST /auth/register`, `/auth/login`, `/auth/logout`; `GET /auth/csrf`, `/auth/config` | `app/controllers/registrations_controller.rb`, `sessions_controller.rb`, `application_controller.rb` | foundation | Forteria-specific JSON auth; opaque DB sessions, Argon2id, одноразовый pre-auth CSRF и rotation; email confirmation/reset/2FA/OAuth/LDAP/remember-me отсутствуют | Real HTTP negative/rotation/cleanup matrix + browser |
| `GET /api/v4/user` | `lib/api/users.rb`, `lib/api/entities/user.rb` | foundation | Текущий пользователь; DTO subset + personal `namespace_id`; admin/profile fields отсутствуют | Real HTTP current-user/reload |
| `GET /api/v4/namespaces` | `lib/api/namespaces.rb` | foundation | Только personal/group namespaces, доступные для project creation | Real HTTP + project create |
| Groups list/create/get/update/delete/subgroups/projects | `lib/api/groups.rb`, `app/models/namespace.rb`, `group.rb` | foundation | Numeric IDs и URL-encoded full path для detail/update/delete; DTO/pagination/filter subset; только empty immediate delete; transfer, shares, delayed deletion и redirects отсутствуют | Real PostgreSQL/API hierarchy/rename/concurrency |
| `GET /api/v4/groups/:id/children` | `app/controllers/groups/children_controller.rb`, `app/finders/group_descendants_finder.rb`, `app/serializers/group_child_entity.rb` | foundation | Forteria REST адаптация CE children flow; direct children для initial/expand, bounded descendant search + required ancestors; unified group/project DTO; `search`, `sort=name_asc|name_desc`, offset `page/per_page` ≤ 100; active/shared/archived filters отсутствуют | Real PostgreSQL privacy/sibling/counts/search/sort/pagination/PAT matrix + production Playwright |
| Group/project members | `lib/api/members.rb`, `app/models/member.rb` | foundation | Direct members only; numeric IDs; `user_id` или `username`, без email invitations, expiry, access requests и inherited-member listing | Real role/grant/demotion/revocation matrix |
| `POST /api/v4/projects` | `lib/api/projects.rb`, `app/services/projects/create_service.rb` | foundation | `namespace_id`, name/path/visibility; синхронный Gitaly create; остальные create options и REST project CRUD отсутствуют | Real Gitaly personal/group projects |
| Auth/users/groups extended REST | `lib/api/users.rb`, `lib/api/groups.rb`, `lib/api/members.rb` | planned | Полная API v4 совместимость не заявляется | Следующие этапы |

Все repository read endpoints используют только official Gitaly RPC. Private project скрывается как 404 для authenticated unauthorized actor и anonymous API caller. Git HTTP missing/invalid credentials возвращает 401 и `WWW-Authenticate` без token details. Pack/blob payloads не буферизуются целиком в Go.

Browser sessions используют HttpOnly cookie и не принимаются Git HTTP/internal API. Cookie mutations требуют `X-CSRF-Token`; PAT requests его не требуют. Anonymous `/auth/csrf` выдаёт отдельный pre-auth credential без user identity; login/register требуют связанный token, одноразово отзывают credential и возвращают новую authenticated session + CSRF. Registration сразу создаёт authenticated browser session. Query-string PAT/session отклоняются. `next` ограничен локальным path. Production требует Secure cookie, local HTTP возможен только при explicit `FORTERIA_ENV=development` и `FORTERIA_SECURE_COOKIES=false`.

Invalid/missing CSRF сохраняет 403; неожиданный PostgreSQL/driver сбой CSRF verification возвращает generic 503 до resource mutation и пишет request ID, operation, error class/detail без secrets. Контракт проверен unit mapping и real PostgreSQL HTTP integration test с test-only driver fault injection.

### Route / authentication / scope security policy

| Route / operation | Browser session | `read_repository` PAT | `write_repository` PAT | Anonymous |
|---|---|---|---|---|
| `GET /api/v4/projects/:id/repository/{branches,tags,tree,commits}`, commit/raw file | CSRF не требуется; role/visibility | Разрешено с role/visibility | Разрешено с role/visibility | Только public repository |
| Git `upload-pack` (fetch/clone/pull) | Cookie не принимается | Разрешено с role/visibility | Разрешено с role/visibility | Только public repository |
| Git `receive-pack` (push) | Cookie не принимается | `403`/Git denial | Разрешено с Developer+ и role policy | `401` |
| `GET /auth/config`, anonymous `GET /auth/csrf` | Разрешено; authenticated CSRF rotation | `403 insufficient_scope` при PAT header | `403 insufficient_scope` при PAT header | Разрешено, no-store |
| `POST /auth/register`, `/auth/login` | Требуется одноразовый pre-auth cookie + CSRF | `403 insufficient_scope` | `403 insufficient_scope` | Только валидная pre-auth связка |
| `GET /api/v4/user`, `/namespaces`; groups read/list | Role/visibility rules | `403 insufficient_scope` | `403 insufficient_scope` | Только публичные group reads, где предусмотрено |
| Group create/update/delete и group membership list/add/update/remove | CSRF + Owner/role policy | `403 insufficient_scope` | `403 insufficient_scope` | `401` для protected routes |
| Project list/show | Role/visibility; anonymous только public | `403 insufficient_scope` | `403 insufficient_scope` | Public только |
| Project create/update/delete и project membership list/add/update/remove | CSRF + namespace/effective role; visibility/delete Owner | `403 insufficient_scope` | `403 insufficient_scope` | `401` для protected routes; private hiding |
| `POST /auth/logout` и другие cookie mutations | Authenticated session + CSRF | `403 insufficient_scope` | `403 insufficient_scope` | `401` |
| Новый general API route | CSRF/role policy | Default deny `403 insufficient_scope` | Default deny `403 insufficient_scope` | Собственная authentication policy |

Scope check выполняется сразу после authentication и до resource lookup/mutation. Невалидный/отсутствующий PAT остаётся `401`; authenticated PAT с недостаточным scope получает безопасный `403` с `{"message":"insufficient_scope"}`. Добавления `api`/`read_api` в этом этапе нет.

Namespace paths используют baseline-compatible ASCII subset; Unicode namespace path отклоняется. Username/email/root/full paths и sibling paths уникальны case-insensitively. Максимум 20 ancestors соответствует baseline. Group rename обновляет descendants атомарно, сохраняет immutable repository path и не создаёт redirects: старый logical URL прекращает работать. Parent transfer, nonempty delete, delayed deletion, inherited/member-all endpoints и group shares не реализованы.

### Namespace metadata authorization

Group detail, group list/subgroups/children/descendant search, project create/list/detail/update и project-creation namespace list используют общий authorization-aware DTO builder. Он применяет тот же Go permission service, что и resource reads: batch lookup выполняется один раз для всех ancestors/parent IDs ответа, а фильтрация — независимо для каждого item. Недоступный private ancestor не включается в `ancestors`/`namespace_ancestors`; `ancestors_truncated` или `namespace_ancestors_truncated` сообщает UI только о наличии скрытой части. `parent_id` равен `null` для root и для parent namespace, который actor не может читать. Недоступный `root_namespace_id` omitted. Канонические `full_path`/`path_with_namespace` текущего accessible resource сохраняются для routing.

UI отображает только полученные authorized ancestors отдельными ссылками. Скрытая часть обозначается нейтральным `…` без имени, ID, count или link; текущий group/project остаётся видимым. New project использует тот же AppBreadcrumbs и `namespace_ancestors` выбранного namespace: ancestors являются ссылками, выбранная group — plain text, смена selector обновляет цепочку без повторных unauthorized GET. Контракт проверяется direct nested Guest/Owner, direct project-only Guest, inherited Maintainer, Owner, anonymous/outsider/sibling matrix, encoded/double-encoded paths и bounded query-count assertions в Stage 3B E2E.

## UI flows

| Flow | Baseline source | Статус | Отличия | Фактическая проверка |
|---|---|---|---|---|
| AppShell и brand | `super_sidebar/components/{super_sidebar,super_topbar,user_menu}.vue`, `framework/super_sidebar.scss`, `super_topbar.scss` | foundation | Forteria lockup + light theme; contextual group/project sidebar, desktop collapse и mobile drawer; global search/notifications/TODO отсутствуют | Production screenshots 1440/375, keyboard/focus, console/network |
| Icons/manifest | Forteria approved master | verified | Все производные из одного PNG; local assets only | Dimensions/MIME/ICO/maskable + production asset checksum |
| Base controls | Pajamas `140.0.2`, framework buttons/forms/flash | foundation | Development preview primitives | Vitest + Playwright states |
| Login/registration/logout/session restore | `app/views/devise/`, `app/controllers/sessions_controller.rb`, `registrations_controller.rb` | foundation | Forteria JSON auth; без email/2FA/OAuth flows | Browser registration/login/reload/logout + security HTTP |
| Groups/members/settings | `app/views/groups/_home_panel*.html.haml`, `groups/show/`, `nested_groups_projects_list/`, `app/finders/group_descendants_finder.rb` | foundation | Path-based group URLs, separate ancestor crumbs, unified lazy tree, create subgroup/project, self-leave; shared/inactive tabs и advanced controls скрыты | Real API matrix + production Playwright desktop/mobile, multi-level expand, latest-request-wins и rename |
| Project list/overview/tree/blob/README/commits/settings | `app/assets/javascripts/repository/`, `repository/components/header_area/breadcrumbs.vue`, `projects/commits/`, `projects/commit/`, `projects/settings/` | foundation | Contextual sidebar и separate ancestor crumbs; GitLab-style routes и DTO subset; longest real ref + `ref_type`; safe Markdown subset; без diff/edit/Web IDE/SSH | Vitest route/sanitization + production Playwright 1440/375 + real Gitaly E2E |
| Home anonymous landing | Forteria brand + GitLab centered anonymous layout | foundation | Центрированный hero с signup-aware actions | Bounding-box centers ≤ 2 px на 1440/375, registration on/off + screenshots |

Screenshots: `docs/screenshots/home-{1440,375}.png`, `design-preview-{1440,375}.png` и вне Git `.cache/stage3b-e2e-*/{home,root-group,nested-group,expanded-tree,project-create-namespace,project-overview,repository-tree-breadcrumbs,group-settings,project-settings,mobile-group,mobile-expanded-tree}-*.png`. Development previews подтверждают foundation; Stage 3B evidence относится к реализованному group/project vertical slice.

### Stage 3 принятый контракт

Реализуемый срез ограничен `GET /api/v4/projects` (`search`, `visibility`, `page`, `per_page`), numeric ID или URL-encoded full path в `GET/PUT/DELETE /api/v4/projects/:id`, project list/overview, tree/blob/commits/commit и `/-/settings/general`. Name/description/path изменяет Maintainer+, visibility и delete — Owner. Update не поддерживает default_branch, transfer, archive, topics или остальные CE attributes. Delete выполняется немедленно через существующий lifecycle; delayed deletion, restore и redirects после rename отсутствуют.

Repository UI использует только существующие official Gitaly readers и REST reads. Дополнительный bounded metadata preview ограничен 1 MiB; raw не буферизуется. Ref resolution использует longest real ref и baseline-compatible `ref_type=heads|tags`; REST resolver также принимает `ref_type=branch|tag`. При неуказанном типе одинакового branch/tag имени детерминированно выбирается branch. Short names сопоставляются с реальными refs через все pagination pages; UI продолжает передавать fully-qualified `refs/heads/*`/`refs/tags/*`. Разрешены omitted default branch, существующие branches/tags и строго полный 40-hex commit SHA. Abbreviated SHA, другие namespaces, root-level custom refs и revision operators возвращают единый `404 Repository Object Not Found`/`404 File Not Found` без Gitaly internals. Markdown ограничен безопасным VNode subset без raw HTML. Diff, blame, compare, repository editing, branch/tag creation, Web IDE, LFS, SSH, star/fork/activity controls и syntax highlighting не входят в этап.

Абсолютные project `web_url` и `http_url_to_repo` формируются только из startup-validated `FORTERIA_EXTERNAL_URL` с однократным escaping nested full path. Request headers не участвуют. Production требует explicit HTTPS origin и Secure cookies; development default — `http://127.0.0.1:18080`. Non-root external path не поддерживается.
