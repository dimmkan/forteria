# Third-party notices

Forteria stage 0 uses unmodified Gitaly and GitLab Workhorse binaries from the official `gitlab/gitlab-ce:19.6.3-ce.0` OCI image, pinned by manifest digest. The final image does not include Rails or the original GitLab Control Plane.

Design token values were adapted from `@gitlab/ui` 140.0.2 under MIT Expat. Relevant upstream copyright and permission notices are preserved in `licenses/`. PostgreSQL, NGINX, Git, S6 Overlay and base OS packages retain their respective licenses supplied by their distributions.
