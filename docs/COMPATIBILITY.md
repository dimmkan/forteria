# Совместимость с GitLab CE

Baseline: GitLab CE source `19.6.3`, см. [UPSTREAM.md](UPSTREAM.md). Матрица описывает только запланированный срез и не заявляет полную совместимость API v4 или UI.

Статусы: `verified` — фактически проверено; `foundation` — технический контракт реализован, baseline parity ещё не заявлен; `planned` — не реализовано.

## API и internal flows

| Endpoint / flow | Baseline source | Статус | Отличия / ограничения | Будущая проверка |
|---|---|---|---|---|
| `GET /health/live` | Forteria technical contract | verified | Не GitLab API; process liveness | Go unit + real HTTP + Docker |
| `GET /health/ready` | Forteria technical contract | verified | Не GitLab API; PostgreSQL/Gitaly/Workhorse dependency statuses | Failure/ready integration + Docker |
| `POST /auth/login`, `POST /auth/logout`, CSRF | GitLab sessions views/controllers | planned | Opaque cookie sessions | Browser login, rotation, CSRF |
| `GET/POST /api/v4/user` | `lib/api/users.rb` | planned | Только сопоставимые поля | Contract DTO/error tests |
| User registration/settings | `lib/api/users.rb`, profile views | planned | Политика registration задаётся конфигурацией | API + browser |
| Personal Access Tokens | `doc/api/personal_access_tokens.md` | planned | Hash, scopes, expiry, revocation | API + Git HTTP PAT |
| `GET /api/v4/namespaces` | `lib/api/namespaces.rb` | planned | Personal/group namespaces | Pagination/visibility tests |
| `GET/POST /api/v4/groups`, subgroup paths | `lib/api/groups.rb` | planned | Нет переноса непустых групп | Recursive hierarchy integration |
| `GET/PATCH/DELETE /api/v4/groups/:id` | `lib/api/groups.rb` | planned | Delete только пустой группы | Atomic rename/delete tests |
| Group/project members | `lib/api/members.rb` | planned | Пять MVP roles | Effective role matrix |
| `GET/POST /api/v4/projects` | `lib/api/projects.rb` | planned | Lifecycle states видны безопасно | PostgreSQL + real Gitaly |
| `GET/PATCH/DELETE /api/v4/projects/:id` | `lib/api/projects.rb` | planned | Immutable physical path | Rename/delete recovery tests |
| `GET /projects/:id/repository/branches` | `lib/api/branches.rb` | planned | Read only | Real Gitaly contract |
| `GET /projects/:id/repository/tags` | `lib/api/tags.rb` | planned | Read only | Real Gitaly contract |
| `GET /projects/:id/repository/tree` | `lib/api/repositories.rb` | planned | Bounded pagination | Tree/pagination tests |
| Repository files/raw/README | `lib/api/repository_files.rb` | planned | Read only, streaming/size limits | Blob and XSS tests |
| `GET /projects/:id/repository/commits[/:sha]` | `lib/api/commits.rb` | planned | List + summary | Real commits fixtures |
| Git HTTP upload/receive pack | `repositories/git_http_controller.rb`, Workhorse | planned | PAT only, canonical project ID | Real Git CLI clone/fetch/pull/push |
| `/api/v4/internal/allowed` | `lib/api/internal/base.rb` | planned | Unix socket + shell JWT secret | Real Gitaly callback contract |
| `/api/v4/internal/pre_receive` | `lib/api/internal/base.rb` | planned | Минимальный подтверждённый response | Push integration |
| `/api/v4/internal/post_receive` | `lib/api/internal/base.rb` | planned | Async post-receive следующих этапов | Push integration |

## UI flows

| Flow | Baseline source | Статус | Отличия | Будущая проверка |
|---|---|---|---|---|
| AppShell | `super_sidebar/`, `framework/super_sidebar.scss` | foundation | Только Forteria brand + development preview, без product navigation | Screenshots 1440/375, keyboard |
| Base controls | Pajamas `140.0.2`, framework buttons/forms/flash | foundation | Минимальные primitives для tokens | Unit + browser states |
| Login/registration | `app/views/devise/`, profile sources | planned | Forteria brand | CE baseline comparison |
| Personal/group lists | `app/views/dashboard/`, `groups/` | planned | Только реализованные controls | Loading/empty/error |
| Create group/subgroup | `app/views/groups/new/`, `pages/groups/new/` | planned | MVP constraints | API + browser |
| Group settings/members | `app/views/groups/settings/`, members sources | planned | Пять roles | Permission matrix |
| Create project | `app/views/projects/new/`, `projects/new_v2/` | planned | Нет import/future controls | Lifecycle integration |
| Project tree/blob/README | `repository/`, `app/views/projects/tree|blob/` | planned | Read only | Real Gitaly + screenshots |
| Branches/tags | `app/views/projects/branches|tags/` | planned | Read only | Real Gitaly |
| Commits list/summary | `projects/commits/`, `projects/commit/` | planned | Diff не входит в MVP | Real Gitaly + screenshots |
| Project/user settings | `projects/settings/`, `profiles/` | planned | Только базовые настройки | Browser + authorization |

Screenshot comparison будет отдельно фиксировать baseline CE screenshot, Forteria screenshot, viewport, browser и осознанные brand diff. Текущие screenshots доказывают только работу tokens/primitives.
