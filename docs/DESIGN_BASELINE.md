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

## Этап 3

Project screens используют compact GitLab breadcrumbs, namespace/project identity, visibility badge, repository tabs, ref/clone dropdowns, bordered tree and commit lists, monospace line-number blob viewer, general settings forms и отдельную danger zone. Layout остаётся в существующем 1296px container с mobile stacking на 375px; плотность и controls наследуют tokens этапа 0. Avatar проекта формируется из initials/нейтральной поверхности и не подменяется Forteria logo.

Обязательные states: project list loading/search-empty/error/pagination; anonymous public, authenticated internal и hidden private; empty/failed/deleting repository; missing ref/path/SHA; ref loading/error/empty; binary/large blob; delete confirmation dialog с explicit full-path input. Dropdowns и dialog доступны с клавиатуры, имеют labels/focus states; tree, breadcrumbs, commit и settings navigation остаются обычными links.

Источники layout: `app/assets/javascripts/repository/pages/tree.vue`, `components/tree_content.vue`, `components/table/`, `components/code_dropdown/`, `app/views/projects/empty.html.haml`, `app/views/projects/blob/show.html.haml`, `app/assets/javascripts/projects/commits/`, `projects/commit/`, `projects/settings/components/project_general_settings.vue`, `app/views/projects/settings/`. Raw HTML из repository не рендерится. Markdown subset реализуется VNodes с sanitized HTTP(S)/relative URLs и safe raster images; unsupported formatting остаётся текстом.

Evidence этапа сохраняется вне Git в `.cache/stage3-browser/` для project list, overview/tree/README, blob, commits, commit summary, empty repository и settings на `1440×1000` и `375×1000`. Screenshots фиксируют реализованный vertical slice, а не полный GitLab CE visual parity.

## Этап 3B

Group и project pages используют единый shell: sticky topbar с Forteria lockup, рабочим user menu и menu/collapse control; contextual sidebar 256px (64px collapsed) содержит только overview/repository, members, commits и settings, доступные текущей реализации и роли. Источники: `super_sidebar/components/super_sidebar.vue`, `super_topbar.vue`, `user_menu.vue`, `framework/super_sidebar.scss`, `super_topbar.scss`. На viewport до 767px sidebar становится modal drawer с overlay, Escape, focus trap и возвратом focus на menu button.

Group header повторяет `app/views/groups/_home_panel.html.haml` и `_home_panel_actions.html.haml`: neutral 48px avatar, name, visibility icon, реальный Group ID с copy feedback и общая action group Create subgroup/Create project. Русские labels используются последовательно: «Создать подгруппу» и «Создать проект». Leave group показывается только при direct membership и требует confirmation.

Отдельные карточки Subgroups/Projects заменены одним `Subgroups and projects` list по `nested_groups_projects_list.vue` и `nested_groups_projects_list_item.vue`. Rows имеют chevron, folder/project icon, initials, separate visibility icon, доступные direct counts либо project `updated_at`. Children получают hierarchy guide и indentation; каждый узел хранит собственные expanded/loading/page состояния. Search/sort controls и empty/loading/error занимают одну list area. Shared/Archived/Inactive tabs не отображаются.

Breadcrumbs строятся из ordered ancestors: Groups и каждый ancestor — отдельные links, current group — text. Project breadcrumbs сохраняют ancestor links на overview/settings/commits. Repository directory links следуют `repository/components/header_area/breadcrumbs.vue`, используют longest real ref, `ref_type` и однократное segment encoding.

Anonymous HomeView объединяет logo, title, tagline и actions в одном flex hero шириной до 640px. Action group имеет `align-self: center`, `justify-content: center`, `margin-inline: auto`, wrapping и `max-width: 100%`; компенсирующие offsets отсутствуют. При `signup_enabled=false` остаётся центрированная одна кнопка.

Evidence вне Git: `.cache/stage3b-e2e-*/`. Обязательные `home-{1440,375}.png`, root/nested group, expanded multi-level tree, preselected project namespace, project overview/settings, repository tree, group settings и mobile expanded tree. Browser acceptance сравнивает центры `.home-page` и `.home-actions` через `getBoundingClientRect()` с допуском 2px и проверяет overflow, drawer keyboard/focus, console/network errors.

## Этап 3C

Глобальное Menu использует отдельную hamburger icon button слева от Forteria lockup по `super_sidebar_toggle.vue`: tertiary 32px control, `aria-label`, `aria-expanded` и `aria-controls`. Projects/Groups удалены из постоянной topbar navigation и находятся в disclosure + `nav`; `role=menu` не применяется. Links сохраняют routes и active states, обычный Tab/Enter и дополнительные ArrowUp/ArrowDown. Escape возвращает focus на trigger, click outside и выбор закрывают navigation. Contextual group/project sidebar остаётся независимым control, включая mobile drawer и focus trap. На mobile Menu и user popover ограничены viewport и используют прежние tokens/density; увеличены touch targets Menu/context trigger до 40px.

User popover содержит визуально отделённый Language block с radio-like RU/EN controls, текущим check state, roving tabindex и Arrow/Home/End keyboard interaction. Login/register используют compact variant того же компонента и общий browser-local state. Длинные английские labels переносятся без изменения routes или control structure. Home actions сохраняют центрирование с delta ≤ 2 px в RU и EN.

Browser evidence включает closed/open Menu и language controls на 1281×688, responsive viewport bounds и zero horizontal overflow на 375, 768, 1024, 1281×688 и 1440, центрирование Home, console/missing-key warnings и asset 404. Оба locale runs выполняются на одном `forteria:0.4.2` candidate без пересборки.
