import { expect, test, type Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { mkdir, stat } from "node:fs/promises";

const fixture = JSON.parse(
  readFileSync(process.env.FORTERIA_STAGE3_FIXTURE!, "utf8"),
) as {
  project_id: number;
  project_path: string;
  empty_path: string;
  private_path: string;
  internal_path: string;
  main_sha: string;
  large_size: number;
  owner: string;
  maintainer: string;
  external_url: string;
};
const evidence = "../.cache/stage3-browser";
const projectRoot = `/${fixture.project_path}`;
const password = process.env.STAGE3_OWNER_PASSWORD!;
const maintainerPassword = process.env.STAGE3_MAINTAINER_PASSWORD!;
if (!password || !maintainerPassword)
  throw new Error("Stage 3 passwords are required");

function watch(page: Page) {
  const errors: string[] = [];
  const failed: string[] = [];
  page.on("console", (message) => {
    if (
      message.type() === "error" &&
      !message.text().includes("401 (Unauthorized)") &&
      !message.text().includes("404 (Not Found)")
    ) {
      errors.push(message.text());
    }
  });
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("response", (response) => {
    if (response.status() >= 500)
      failed.push(`${response.status()} ${response.url()}`);
  });
  return { errors, failed };
}

function encodedPath(value: string) {
  return value.split("/").map(encodeURIComponent).join("/");
}

async function login(page: Page, username: string, secret: string) {
  await page.goto("/login");
  await page.getByLabel("Username или email").fill(username);
  await page.getByLabel("Пароль", { exact: true }).fill(secret);
  await page.getByRole("button", { name: "Войти", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: `Добро пожаловать, ${username}` }),
  ).toBeVisible();
}

async function logout(page: Page) {
  await page.locator(".user-summary").click();
  await page.getByRole("button", { name: "Выйти", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Вход в Forteria" }),
  ).toBeVisible();
}

async function screenshot(page: Page, name: string, width: number) {
  await mkdir(evidence, { recursive: true });
  await page.screenshot({
    path: `${evidence}/${name}-${width}.png`,
    fullPage: true,
  });
}

async function expectNoOverflow(page: Page) {
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth,
    ),
  ).toBe(false);
}

for (const width of [1440, 375]) {
  test(`stage3 anonymous repository, refs, commits and raw at ${width}px`, async ({
    page,
  }) => {
    const { errors, failed } = watch(page);
    await page.setViewportSize({ width, height: 1000 });
    await page.goto("/projects");
    await expect(
      page.getByRole("heading", { name: "Проекты", exact: true }),
    ).toBeVisible();
    await page.getByLabel("Поиск проектов").fill("Maintainer update");
    await page.getByRole("button", { name: "Найти", exact: true }).click();
    await expect(
      page.getByText("Repo maintained", { exact: true }),
    ).toBeVisible();
    await expect(page.getByText("private-repo", { exact: true })).toHaveCount(
      0,
    );
    await screenshot(page, "project-list", width);

    await page.goto(projectRoot);
    await expect(
      page.getByRole("heading", { name: "Repo maintained", exact: true }),
    ).toBeVisible();
    await expect(
      page.getByRole("heading", { name: "Stage 3 repository", exact: true }),
    ).toBeVisible();
    await expect(page.locator(".markdown-body")).toContainText(
      "<script>window.__stage3Xss = true</script>",
    );
    expect(await page.locator('a[href^="javascript:"]').count()).toBe(0);
    expect(
      await page.evaluate(
        () => (window as unknown as { __stage3Xss?: boolean }).__stage3Xss,
      ),
    ).toBeUndefined();
    await page.locator(".clone-dropdown summary").click();
    const cloneURL = await page.getByLabel("Clone with HTTPS").inputValue();
    expect(cloneURL).toBe(
      `${fixture.external_url}/${fixture.project_path}.git`,
    );
    expect(cloneURL).not.toContain("forteria_pat");
    expect(cloneURL).not.toContain("forteria_session");
    expect(cloneURL).not.toContain("csrf");
    await page.getByRole("button", { name: "Скопировать HTTPS URL" }).click();
    await expect(page.getByRole("status")).not.toBeEmpty();
    await page.locator(".clone-dropdown summary").click();
    await screenshot(page, "project-overview", width);

    await page.goto(
      `${projectRoot}/-/tree/feature/nested/docs/nested?ref_type=heads`,
    );
    await expect(page.getByRole("link", { name: /^file.txt/ })).toBeVisible();
    await page.reload();
    await expect(page.getByRole("link", { name: /^file.txt/ })).toBeVisible();

    const unicode = "unicode/файл #? 100%.txt";
    await page.goto(`${projectRoot}/-/blob/main/${encodedPath(unicode)}`);
    await expect(
      page.getByText("Unicode <script>alert(1)</script> 100% # ?", {
        exact: true,
      }),
    ).toBeVisible();
    await page.reload();
    await expect(page.locator(".blob-line-number").first()).toHaveText("1");
    await screenshot(page, "project-blob", width);

    await page.goto(`${projectRoot}/-/blob/main/xss.html`);
    await expect(
      page.getByText("<script>window.__stage3Xss=true</script>", {
        exact: true,
      }),
    ).toBeVisible();
    expect(
      await page.evaluate(
        () => (window as unknown as { __stage3Xss?: boolean }).__stage3Xss,
      ),
    ).toBeUndefined();

    await page.goto(`${projectRoot}/-/blob/main/binary.dat`);
    await expect(
      page.getByText("Binary file не отображается как text.", { exact: false }),
    ).toBeVisible();
    await page.goto(`${projectRoot}/-/blob/main/large.bin`);
    await expect(
      page.getByText("Preview ограничен 1 MiB.", { exact: false }),
    ).toBeVisible();
    const downloadEvent = page.waitForEvent("download");
    await page.getByRole("link", { name: "Download raw", exact: true }).click();
    const download = await downloadEvent;
    const downloadedPath = `${evidence}/large-${width}.bin`;
    await mkdir(evidence, { recursive: true });
    await download.saveAs(downloadedPath);
    expect((await stat(downloadedPath)).size).toBe(fixture.large_size);

    await page.goto(`${projectRoot}/-/tree/same/name?ref_type=heads`);
    await expect(
      page.getByRole("link", { name: /^branch-marker.txt/ }),
    ).toBeVisible();
    await page.goto(`${projectRoot}/-/tree/same/name?ref_type=tags`);
    await expect(
      page.getByRole("link", { name: /^branch-marker.txt/ }),
    ).toHaveCount(0);
    await page.locator(".ref-dropdown summary").click();
    await page.getByLabel("Поиск branch или tag").fill("release");
    await page.getByRole("link", { name: "release/v1", exact: true }).click();
    await expect(page).toHaveURL(/ref_type=tags/);

    await page.goto(`${projectRoot}/-/commits/main`);
    await expect(page.getByText("History 25", { exact: true })).toBeVisible();
    await screenshot(page, "project-commits", width);
    await page.getByRole("button", { name: "Вперёд", exact: true }).click();
    await expect(page.getByText("History 15", { exact: true })).toBeVisible();
    await page.getByRole("button", { name: "Вперёд", exact: true }).click();
    const xssCommit = page
      .locator(".commit-title")
      .filter({ hasText: "<script>" });
    await expect(xssCommit).toBeVisible();
    await xssCommit.click();
    await expect(page.locator(".commit-message")).toContainText("<script>");
    expect(
      await page.evaluate(
        () => (window as unknown as { __stage3Xss?: boolean }).__stage3Xss,
      ),
    ).toBeUndefined();

    await page.goto(`${projectRoot}/-/commit/${fixture.main_sha}`);
    await expect(
      page.locator("code").filter({ hasText: fixture.main_sha }).first(),
    ).toBeVisible();
    await screenshot(page, "project-commit", width);
    await page
      .getByRole("link", { name: "Browse files at this commit", exact: true })
      .click();
    await expect(page.getByRole("link", { name: /^README.md/ })).toBeVisible();

    await page.goto(`${projectRoot}/-/tree/missing/ref`);
    await expect(
      page.getByText("Repository Object Not Found", { exact: false }),
    ).toBeVisible();
    await page.goto(`${projectRoot}/-/tree/refs/review2-hidden/secret`);
    await expect(
      page.getByText("Repository Object Not Found", { exact: false }),
    ).toBeVisible();
    await expect(page.locator(".tree-row")).toHaveCount(0);
    await page.goto(
      `${projectRoot}/-/commit/0000000000000000000000000000000000000000`,
    );
    await expect(
      page.getByText("Commit Not Found", { exact: false }),
    ).toBeVisible();

    await page.goto(`/${fixture.empty_path}`);
    await expect(
      page.getByRole("heading", {
        name: "The repository for this project is empty",
      }),
    ).toBeVisible();
    await expect(page.locator(".empty-instructions code")).toContainText(
      "git push -u origin main",
    );
    await screenshot(page, "project-empty", width);

    await page.goto(`/${fixture.private_path}`);
    await expect(
      page.getByText("Project Not Found", { exact: false }),
    ).toBeVisible();
    await expect(
      page.getByRole("heading", { name: "Private", exact: true }),
    ).toHaveCount(0);
    await page.goto(`/${fixture.internal_path}`);
    await expect(
      page.getByText("Project Not Found", { exact: false }),
    ).toBeVisible();
    await expectNoOverflow(page);
    expect(errors).toEqual([]);
    expect(failed).toEqual([]);
  });

  test(`stage3 role-aware settings, rename and delete at ${width}px`, async ({
    page,
  }) => {
    const { errors, failed } = watch(page);
    await page.setViewportSize({ width, height: 1000 });
    await login(page, fixture.maintainer, maintainerPassword);
    await page.goto(`/stage3/ui-settings-${width}/-/settings/general`);
    await expect(
      page.getByLabel("Project name", { exact: true }),
    ).toBeVisible();
    await expect(
      page.getByLabel("Project visibility", { exact: true }),
    ).toHaveCount(0);
    await expect(
      page.getByRole("button", { name: "Удалить проект", exact: true }),
    ).toHaveCount(0);
    await logout(page);

    await login(page, fixture.owner, password);
    await page.goto(`/stage3/ui-settings-${width}/-/settings/general`);
    await page
      .getByLabel("Project description", { exact: true })
      .fill("Updated through production browser");
    await page
      .getByLabel("Project path", { exact: true })
      .fill(`ui-settings-${width}-renamed`);
    await page
      .getByRole("button", { name: "Сохранить изменения", exact: true })
      .click();
    await expect(page).toHaveURL(
      new RegExp(`ui-settings-${width}-renamed/-/settings/general$`),
    );
    await expect(
      page.getByText("Настройки сохранены", { exact: true }),
    ).toBeVisible();
    await page
      .getByLabel("Project visibility", { exact: true })
      .selectOption("internal");
    await page
      .getByRole("button", { name: "Изменить visibility", exact: true })
      .click();
    await expect(
      page.getByText("Visibility обновлена и уже применяется", { exact: true }),
    ).toBeVisible();
    await page
      .getByLabel("Project visibility", { exact: true })
      .selectOption("public");
    await page
      .getByRole("button", { name: "Изменить visibility", exact: true })
      .click();
    await screenshot(page, "project-settings", width);

    await page.goto(`/stage3/ui-delete-${width}/-/settings/general`);
    await page
      .getByRole("button", { name: "Удалить проект", exact: true })
      .click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    await page.getByLabel("Full project path", { exact: true }).fill("wrong");
    await expect(
      page.getByRole("button", { name: "Удалить навсегда", exact: true }),
    ).toBeDisabled();
    await page
      .getByLabel("Full project path", { exact: true })
      .fill(`stage3/ui-delete-${width}`);
    await page
      .getByRole("button", { name: "Удалить навсегда", exact: true })
      .click();
    await expect(page).toHaveURL(/\/projects$/);
    await expect(
      page.getByText(`stage3/ui-delete-${width}`, { exact: true }),
    ).toHaveCount(0);
    await expectNoOverflow(page);
    expect(errors).toEqual([]);
    expect(failed).toEqual([]);
  });
}
