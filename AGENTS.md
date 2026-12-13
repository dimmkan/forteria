# Forteria — постоянные правила разработки

Этот файл является обязательным контекстом для любого агента, работающего с репозиторием. Не изменяй цель продукта, выбранный стек или архитектурные инварианты без явного решения пользователя и соответствующего ADR.

## 1. Продукт и конечная цель

**Название продукта:** Forteria.

**Конечная цель:** полный функциональный и внешний клон актуальной стабильной версии GitLab Community Edition с собственным брендом Forteria.

MVP — только первый этап движения к этой цели. Нельзя переопределять продукт как «просто Git-хостинг», «внутренний инструмент с несколькими экранами» или «GitLab-подобную панель». После MVP развитие продолжается до функционального и визуального паритета с CE.

Целевой baseline — последняя стабильная версия GitLab CE на момент очередного цикла синхронизации. Внутри этапа версия неизменна. Обновление baseline выполняется отдельным этапом с анализом изменений, миграциями и обновлением compatibility matrix. Не использовать `main`/`master` как нестабильную основу.

Не переносить EE-only код и функции без отдельного решения и проверки лицензии. Forteria — независимый продукт, не аффилированный с GitLab.

## 2. Бренд и внешний стиль

С самого начала воспроизводим внешний стиль, плотность, раскладку, навигацию, компоненты, состояния и взаимодействия GitLab CE, но используем собственный бренд **Forteria**.

- Название, логотип, favicon, product title и служебные имена — Forteria.
- Не использовать имя или логотип GitLab как идентичность Forteria.
- Не выдумывать собственный визуальный язык вместо GitLab: никаких generic admin dashboard, Material Design, стандартной темы Element Plus или самодельных «улучшений».
- UI framework можно использовать для поведения компонентов, но визуальный слой обязан соответствовать зафиксированному GitLab baseline.
- Цвета, типографика, размеры, отступы, borders, shadows, focus и состояния задаются через design tokens. Не разбрасывать произвольные значения по компонентам.
- Для ключевых экранов вести screenshot comparison с выбранным CE baseline. Расхождения документировать и устранять осознанно.
- Поддерживать loading, empty, error, disabled, hover, focus-visible, active и keyboard states, а не только статичный «красивый» экран.
- Не показывать активные разделы и кнопки будущих функций. Скрывать их до появления реальной реализации.
- MVP использует основной GitLab theme через tokens; остальные темы добавляются позже без изменения компонентной архитектуры.

Основной слоган: **«Ваша разработка. Ваша инфраструктура.»**

## 3. Обязательный стек

- Backend: Go, модульный монолит.
- Frontend: Vue 3, TypeScript, Vite, Vue Router, Pinia.
- Метаданные: PostgreSQL.
- Git-репозитории: Gitaly с первого интеграционного этапа.
- Git HTTP: GitLab Workhorse + Go authorization/internal API.
- Web/API: Go Control Plane.
- Production distribution: официальный versioned all-in-one Docker image с Go, Vue static, PostgreSQL, Gitaly, Workhorse и NGINX.
- Docker Compose — необязательный convenience wrapper, не второй обязательный runtime.
- Визуальный источник: зафиксированный GitLab CE stable baseline.

Запрещено заменять этот стек без явного решения пользователя. В частности, запрещены Rails, Ruby application backend, Sidekiq, SQLite, прямой filesystem access к репозиториям, `go-git` или системный `git` как замена Gitaly. Redis, Praefect, Kubernetes и дополнительные сервисы добавляются только тогда, когда их действительно требует реализуемый этап.

All-in-one image должен использовать lightweight process supervisor вместо systemd, иметь healthcheck, graceful shutdown, автоматические защищённые миграции и явные persistent volumes для конфигурации и данных. Секреты не встраиваются в image. PostgreSQL и repository storage по умолчанию находятся внутри контейнера, а их данные — на persistent volumes. Возможность вынести зависимости во внешние сервисы добавляется отдельным этапом, не усложняя MVP.

## 4. Архитектура

Go Control Plane состоит из внутренних модулей: auth, namespaces, groups, projects, permissions, repositories, gitaly, githttp, internalapi, httpapi, database, config и observability. Это один backend-модульный монолит, а не набор микросервисов.

Основные потоки:

- Browser → NGINX → Go API / Vue static → PostgreSQL или Gitaly RPC.
- Git HTTP → NGINX → Workhorse → Go authorization/internal API → Workhorse → Gitaly SmartHTTP.
- Gitaly callbacks/hooks → только задокументированные internal endpoints Go, если они требуются выбранным релизом.

Gitaly управляет только Git-данными. Пользователи, права, группы, проекты, токены и остальные метаданные хранятся в PostgreSQL. Vue никогда не обращается к Gitaly напрямую.

Точные RPC, headers, metadata, callback и Workhorse response contracts изучаются в исходниках выбранного релиза. Нельзя выдумывать их по памяти или копировать из другой версии без проверки.

## 5. Неизменяемые правила репозиториев

- Весь доступ к Git-данным — через официальный Gitaly RPC.
- Repository `relative_path` неизменяем и не зависит от namespace/project path.
- Создание и удаление проекта имеют явные lifecycle states: `creating`, `ready`, `failed`, `deleting`, `deleted`.
- Не изображать общую ACID-транзакцию PostgreSQL и Gitaly: использовать идемпотентные операции и recovery/reconciliation.
- Rename группы или проекта не меняет физический repository path.
- Git и RPC данные передаются потоково, с context cancellation, timeout и resource limits.
- Pack-files и большие ответы нельзя целиком буферизовать в память.

## 6. MVP

MVP включает:

1. Пользователей, регистрацию, вход и opaque browser sessions.
2. Personal Access Tokens с hashing, expiration, revocation и scopes.
3. Персональные namespaces.
4. Иерархические группы и подгруппы.
5. Проекты и public/internal/private visibility.
6. Guest, Reporter, Developer, Maintainer и Owner.
7. Создание и удаление репозитория через Gitaly.
8. Настоящие Git HTTP clone/fetch/pull/push через Workhorse и Gitaly.
9. Ветки и теги на чтение, tree, blob, README, commits list и commit summary.
10. Базовые настройки проекта, группы и пользователя.
11. Health checks, structured logs, request ID и recovery lifecycle operations.
12. Versioned all-in-one Docker image с persistent volumes, healthcheck, документированными upgrade/rollback и backup/restore.

Вложенные группы обязательны:

- adjacency list `parent_id` + PostgreSQL recursive CTE;
- `path`, `full_path`, `depth`, configurable max depth;
- уникальность path среди siblings и глобальная уникальность full_path;
- запрет циклов и неподходящих parent types;
- наследование ролей сверху вниз, но не между sibling-группами;
- effective role — максимум ancestor/direct group/project membership;
- visibility потомка не менее ограничена, чем visibility предка;
- атомарный rename с обновлением full_path потомков;
- запрет удаления непустой группы;
- перемещение непустых групп между родителями не входит в MVP.

Issues, merge requests, CI/CD, SSH, GraphQL, LFS, registry, web IDE и другие функции добавляются после соответствующего этапа. Их отсутствие в MVP не отменяет конечную цель полного CE-клона.

## 7. API и совместимость

- `/auth/*` — browser login/logout/csrf.
- `/api/v4/*` — реализуемый GitLab-совместимый срез.
- `/internal/*` — защищённые служебные вызовы.

Не заявлять полную совместимость с GitLab API v4. Вести `docs/COMPATIBILITY.md`: endpoint или UI flow, baseline source, степень совместимости, отличия и тесты. DTO и поведение сверять с baseline, а не догадываться.

Frontend и backend используют единый типобезопасный контракт, предпочтительно generated TypeScript client из OpenAPI. Не дублировать несогласованные DTO вручную.

## 8. Безопасность

- Пароли — Argon2id.
- Session и PAT — случайные opaque tokens; в БД только хэши.
- Browser cookies — HttpOnly, Secure в production, SameSite=Lax; CSRF для изменяющих cookie-authenticated запросов.
- Git HTTP — username + PAT, не browser session cookie.
- Все проверки доступа — через единый permission service.
- Internal endpoints недоступны извне и аутентифицируются отдельно.
- Repository определяется через canonical project ID и БД, не через доверенный пользовательский path.
- Предусмотреть защиту от IDOR, path traversal, XSS, CSRF, session fixation, SSRF, command injection, token leakage и неограниченных request bodies.
- Секреты не коммитить и не выводить в логи. Использовать `.env.example` без реальных значений.

## 9. Рабочий процесс агента

1. Перед задачей прочитать этот файл, `docs/ARCHITECTURE.md`, `docs/COMPATIBILITY.md`, `docs/UPSTREAM.md` и относящиеся ADR.
2. Сначала исследовать baseline source, затем проектировать и писать код.
3. Выполнять только текущий этап. Не переходить к следующему без явного промпта пользователя.
4. Работать небольшими вертикальными срезами: backend, permissions, UI и тесты вместе, если у функции есть UI.
5. Не менять архитектуру молча. Необходимое изменение оформлять ADR и останавливаться, если требуется решение пользователя.
6. Не использовать mocks как доказательство интеграции с Gitaly, Workhorse, PostgreSQL или Git CLI client.
7. Не скрывать failing tests, не отключать проверки и не ослаблять assertions ради зелёного результата.
8. Не выполнять destructive DB/Git operations и не менять git history без разрешения. Не делать push или commits, если пользователь этого не запросил.
9. Не создавать обширную документацию ради документации. Поддерживать только актуальные рабочие документы.
10. Если требование непонятно или обнаружен архитектурный блокер — остановиться и сформулировать конкретный вопрос с вариантами.

## 10. Definition of Done

Для каждого этапа:

- реализованы только заявленные возможности, без неработающих заглушек;
- выполнены unit/integration/browser проверки, относящиеся к задаче;
- acceptance criteria воспроизведены фактически;
- для Git flow использован настоящий системный Git client и реальные Gitaly/Workhorse;
- `go test ./...`, `go vet ./...`, frontend typecheck/tests/build проходят, если соответствующий код существует;
- UI проверен в браузере без console errors и failed unexpected requests;
- ключевые экраны сравнены с GitLab baseline;
- документация и compatibility matrix обновлены;
- известные ограничения перечислены явно.

Финальный отчёт этапа: реализовано, изменённые области, выполненные команды и их фактический результат, screenshots/E2E evidence, ограничения, блокеры и предлагаемый следующий этап. Не писать «готово», если хотя бы один обязательный критерий не выполнен.

## 11. Дорожная карта после MVP

Последовательно добавлять полный CE parity: repository diff и blame → issues → merge requests, discussions и approvals → SSH → webhooks и расширение API → CI/CD и GitLab Runner → artifacts/LFS/registry → search и advanced repository features → остальные CE-подсистемы, themes, administration, observability, backup/restore и upgrade compatibility.

Порядок можно корректировать по зависимостям, но нельзя объявлять продукт завершённым до полного функционального и внешнего паритета с актуальным GitLab CE baseline.
