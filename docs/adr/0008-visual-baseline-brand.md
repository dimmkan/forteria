# ADR 0008: GitLab visual baseline с брендом Forteria

Статус: принято. Дата: 2026-12-13.

Визуальным источником является GitLab CE `19.6.3` и Pajamas `@gitlab/ui` `140.0.2`. Layout, density, typography, controls, interaction и states воспроизводятся через tokens и поэкранный screenshot comparison. Собственный визуальный язык и стандартная тема UI framework не подменяют baseline.

Продукт использует Forteria wordmark, logo, favicon и слоган «Ваша разработка. Ваша инфраструктура.». GitLab logo и имя не используются как идентичность. Этап 0 фиксирует только light theme и минимальные primitives/AppShell; остальные themes добавляются без переписывания компонентов. Будущие разделы и неработающие controls не отображаются.

Этап 1 фиксирует единственный approved master `brand/source/forteria-master.png`. Все navigation/full/monochrome/favicon/PWA variants воспроизводимо генерируются из него `brand/generate.py`; independent geometry не допускается. Малые icons используют упрощённый symbol без wordmark, maskable — центральную safe area.
