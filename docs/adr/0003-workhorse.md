# ADR 0003: Workhorse для Git HTTP

Статус: принято. Дата: 2026-12-13.

NGINX направляет Git HTTP в official GitLab Workhorse `19.6.3`. Workhorse выполняет pre-authorization к Go, получает `application/vnd.gitlab-workhorse+json` с canonical `Repository`, `GitalyServer` и идентичностью пользователя, затем вызывает Gitaly SmartHTTPService. Browser/API traffic идёт напрямую в Go.

Workhorse internal requests аутентифицируются HS256 JWT из отдельного base64 32-byte secret. Gitaly callbacks используют отдельный secret. Browser session cookies не принимаются для Git HTTP; используется username + PAT. Pack data остаётся потоковым, включая sidechannel upload-pack.
