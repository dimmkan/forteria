# Design baseline

Источник: GitLab CE `19.6.3`, Pajamas `@gitlab/ui` `140.0.2`. Полные пути и лицензии: [UPSTREAM.md](UPSTREAM.md).

## Значения этапа 0

`web/src/styles/tokens.css` содержит адаптированные light-theme значения из `src/tokens/build/css/tokens.css`: palette, typography, spacing scale, borders, shadows, controls, focus и feedback states. Размеры controls сверены с Pajamas `src/components/base/button/button.scss`, `components/base/form/form_input/form_input.scss`, `components/base/alert/alert.scss` и GitLab `app/assets/stylesheets/framework/buttons.scss`, `forms.scss`.

Основа: 14px body/20px line-height, 8px-based spacing scale, 32px medium controls, 4px/8px radii, neutral surfaces и blue focus ring. Forteria brand задаёт только logo/wordmark и не заменяет GitLab visual language. Реализован один light theme.

Этап 1 использует утверждённый `brand/source/forteria-master.png`. AppShell содержит master-derived horizontal lockup 126×28 (112×25 на mobile), HomeView — полный logo. Favicon/PWA используют только упрощённый symbol без wordmark; maskable symbol занимает 58% canvas. Light/dark и monochrome variants, clear space и минимальные размеры зафиксированы в `brand/README.md`.

AppShell сверяется по `app/assets/javascripts/super_sidebar/components/super_sidebar.vue`, `super_topbar.vue`, `app/assets/stylesheets/framework/super_sidebar.scss`, `variables.scss`. На этапе 0 представлены header, skip link и content container без product navigation.

## Viewports и browser checks

Обязательные viewports: `1440×1000` desktop и `375×1000` mobile. Browser: Chromium/Chrome через Playwright. Проверяются keyboard interaction, disabled/loading/error states, console/page errors, document overflow и working controls. Evidence: `docs/screenshots/design-preview-1440.png`, `design-preview-375.png`.

Эти screenshots не являются доказательством GitLab visual parity; они подтверждают соответствие фундамента выбранным tokens.

## Screenshot comparison MVP

При реализации каждого экрана сохраняются CE baseline и Forteria screenshots на тех же viewport/browser/data state, затем фиксируются brand-only и неосознанные отличия.

- Login и registration: `app/views/devise/sessions/`, `app/views/devise/registrations/`.
- Personal projects/groups dashboard: `app/views/dashboard/`, `app/assets/javascripts/homepage/`.
- Create group/subgroup: `app/views/groups/new/`, `app/assets/javascripts/pages/groups/new/`.
- Group overview/settings/members: `app/views/groups/`, `app/assets/javascripts/groups/`.
- Create project: `app/views/projects/new/`, `app/assets/javascripts/projects/new_v2/`.
- Project tree/README: `app/assets/javascripts/repository/pages/tree.vue`, `repository/components/tree_content.vue`, `app/views/projects/tree/`.
- Blob: `app/views/projects/blob/show.html.haml`, `app/assets/javascripts/blob/`, `repository/`.
- Branches/tags: `app/views/projects/branches/`, `app/views/projects/tags/`.
- Commits list/summary: `app/assets/javascripts/projects/commits/components/commit_list_app.vue`, `projects/commit/`, `app/views/projects/commits/show.html.haml`, `app/views/projects/commit/show.html.haml`.
- Project/group/user settings: `app/assets/javascripts/projects/settings/`, `groups/settings/`, `app/views/profiles/`.
- Loading, empty, error, disabled и keyboard states обязательны для каждого flow.


## Этап 2

Auth pages используют compact centered forms, а groups — GitLab-подобные breadcrumbs, page header, tabs, bordered content lists, table density и standard controls поверх существующих tokens. AppShell сохраняет Forteria lockup, добавляет рабочие groups/project navigation и current-user actions. Недоступные settings/admin controls скрываются по effective role, но backend остаётся security boundary.

Browser evidence сохраняется вне Git в `.cache/stage2-browser/`: `members-{1440,375}.png`, `settings-{1440,375}.png`, `home-{1440,375}.png`. Проверены registration/login/reload/logout, group create/members/rename, console/network, keyboard-accessible native controls, mobile overflow и Forteria branding. Эти screenshots подтверждают реализованный vertical slice и не заявляют полный GitLab CE visual parity.
