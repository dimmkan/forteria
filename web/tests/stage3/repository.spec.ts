import { expect, test, type Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { mkdir, stat } from "node:fs/promises";
import { installLocale, locale, tr } from "../locale";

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
const evidence = `../.cache/stage3-browser/${locale}`;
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
  await page.getByLabel(tr("auth.loginOrEmail")).fill(username);
  await page.getByLabel(tr("auth.password"), { exact: true }).fill(secret);
  await page
    .getByRole("button", { name: tr("auth.login"), exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: tr("auth.welcome", { name: username }) }),
  ).toBeVisible();
}

async function logout(page: Page) {
  await page.locator(".user-summary").click();
  await page
    .getByRole("button", { name: tr("auth.logout"), exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: tr("auth.loginTitle") }),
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
  test(`stage3 anonymous repository, refs, commits and raw at ${width}px (${locale})`, async ({
    page,
  }) => {
    await installLocale(page);
    const { errors, failed } = watch(page);
    await page.setViewportSize({ width, height: 1000 });
    await page.goto("/projects");
    await expect(
      page.getByRole("heading", { name: tr("common.projects"), exact: true }),
    ).toBeVisible();
    await page.getByLabel(tr("projects.searchLabel")).fill("Maintainer update");
    await page
      .getByRole("button", { name: tr("common.search"), exact: true })
      .click();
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
    const cloneURL = await page
      .getByLabel(tr("repository.cloneHttps"))
      .inputValue();
    expect(cloneURL).toBe(
      `${fixture.external_url}/${fixture.project_path}.git`,
    );
    expect(cloneURL).not.toContain("forteria_pat");
    expect(cloneURL).not.toContain("forteria_session");
    expect(cloneURL).not.toContain("csrf");
    await page
      .getByRole("button", { name: tr("repository.copyHttps") })
      .click();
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
      page.getByText(tr("repository.binaryPreview"), { exact: false }),
    ).toBeVisible();
    await page.goto(`${projectRoot}/-/blob/main/large.bin`);
    await expect(
      page.getByText(tr("repository.largePreview").split("{size}")[0], {
        exact: false,
      }),
    ).toBeVisible();
    const downloadEvent = page.waitForEvent("download");
    await page
      .getByRole("link", { name: tr("repository.downloadRaw"), exact: true })
      .click();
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
    await page.getByLabel(tr("repository.refSearch")).fill("release");
    await page.getByRole("link", { name: "release/v1", exact: true }).click();
    await expect(page).toHaveURL(/ref_type=tags/);

    await page.goto(`${projectRoot}/-/commits/main`);
    await expect(page.getByText("History 25", { exact: true })).toBeVisible();
    await screenshot(page, "project-commits", width);
    await page
      .getByRole("button", { name: tr("common.next"), exact: true })
      .click();
    await expect(page.getByText("History 15", { exact: true })).toBeVisible();
    await page
      .getByRole("button", { name: tr("common.next"), exact: true })
      .click();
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
      .getByRole("link", { name: tr("repository.browseAtCommit"), exact: true })
      .click();
    await expect(page.getByRole("link", { name: /^README.md/ })).toBeVisible();

    await page.goto(`${projectRoot}/-/tree/missing/ref`);
    await expect(
      page.getByText(tr("errors.repositoryObjectNotFound"), { exact: false }),
    ).toBeVisible();
    await page.goto(`${projectRoot}/-/tree/refs/review2-hidden/secret`);
    await expect(
      page.getByText(tr("errors.repositoryObjectNotFound"), { exact: false }),
    ).toBeVisible();
    await expect(page.locator(".tree-row")).toHaveCount(0);
    await page.goto(
      `${projectRoot}/-/commit/0000000000000000000000000000000000000000`,
    );
    await expect(
      page.getByText(tr("errors.commitNotFound"), { exact: false }),
    ).toBeVisible();

    await page.goto(`/${fixture.empty_path}`);
    await expect(
      page.getByRole("heading", {
        name: tr("repository.emptyTitle"),
      }),
    ).toBeVisible();
    await expect(page.locator(".empty-instructions code")).toContainText(
      "git push -u origin main",
    );
    await screenshot(page, "project-empty", width);

    await page.goto(`/${fixture.private_path}`);
    await expect(
      page.getByText(tr("errors.projectNotFound"), { exact: false }),
    ).toBeVisible();
    await expect(
      page.getByRole("heading", { name: "Private", exact: true }),
    ).toHaveCount(0);
    await page.goto(`/${fixture.internal_path}`);
    await expect(
      page.getByText(tr("errors.projectNotFound"), { exact: false }),
    ).toBeVisible();
    await expectNoOverflow(page);
    expect(errors).toEqual([]);
    expect(failed).toEqual([]);
  });

  test(`stage3 role-aware settings, rename and delete at ${width}px (${locale})`, async ({
    page,
  }) => {
    await installLocale(page);
    const { errors, failed } = watch(page);
    await page.setViewportSize({ width, height: 1000 });
    await login(page, fixture.maintainer, maintainerPassword);
    await page.goto(
      `/stage3/ui-settings-${locale}-${width}/-/settings/general`,
    );
    await expect(
      page.getByLabel(tr("settings.projectName"), { exact: true }),
    ).toBeVisible();
    await expect(
      page.getByLabel(tr("settings.projectVisibility"), { exact: true }),
    ).toHaveCount(0);
    await expect(
      page.getByRole("button", {
        name: tr("settings.deleteProject"),
        exact: true,
      }),
    ).toHaveCount(0);
    await logout(page);

    await login(page, fixture.owner, password);
    await page.goto(
      `/stage3/ui-settings-${locale}-${width}/-/settings/general`,
    );
    await page
      .getByLabel(tr("settings.description"), { exact: true })
      .fill("Updated through production browser");
    await page
      .getByLabel(tr("settings.projectPath"), { exact: true })
      .fill(`ui-settings-${locale}-${width}-renamed`);
    await page
      .getByRole("button", { name: tr("common.save"), exact: true })
      .click();
    await expect(page).toHaveURL(
      new RegExp(`ui-settings-${locale}-${width}-renamed/-/settings/general$`),
    );
    await expect(
      page.getByText(tr("common.saved"), { exact: true }),
    ).toBeVisible();
    await page
      .getByLabel(tr("settings.projectVisibility"), { exact: true })
      .selectOption("internal");
    await page
      .getByRole("button", {
        name: tr("settings.changeVisibility"),
        exact: true,
      })
      .click();
    await expect(
      page.getByText(tr("settings.visibilityUpdated"), { exact: true }),
    ).toBeVisible();
    await page
      .getByLabel(tr("settings.projectVisibility"), { exact: true })
      .selectOption("public");
    await page
      .getByRole("button", {
        name: tr("settings.changeVisibility"),
        exact: true,
      })
      .click();
    await screenshot(page, "project-settings", width);

    await page.goto(`/stage3/ui-delete-${locale}-${width}/-/settings/general`);
    await page
      .getByRole("button", { name: tr("settings.deleteProject"), exact: true })
      .click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    await page
      .getByLabel(tr("settings.fullPath"), { exact: true })
      .fill("wrong");
    await expect(
      page.getByRole("button", {
        name: tr("settings.deleteForever"),
        exact: true,
      }),
    ).toBeDisabled();
    await page
      .getByLabel(tr("settings.fullPath"), { exact: true })
      .fill(`stage3/ui-delete-${locale}-${width}`);
    await page
      .getByRole("button", { name: tr("settings.deleteForever"), exact: true })
      .click();
    await expect(page).toHaveURL(/\/projects$/);
    await expect(
      page.getByText(`stage3/ui-delete-${locale}-${width}`, { exact: true }),
    ).toHaveCount(0);
    await expectNoOverflow(page);
    expect(errors).toEqual([]);
    expect(failed).toEqual([]);
  });
}
