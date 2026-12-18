import { expect, test, type Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { mkdir, writeFile } from "node:fs/promises";
import { resolve } from "node:path";
import { expectNoRawKeys, installLocale, locale, tr, trFor } from "../locale";

const fixture = JSON.parse(
  readFileSync(process.env.FORTERIA_STAGE3C_FIXTURE!, "utf8"),
) as { owner: string; project_path: string; root_group_path: string };
const password = process.env.STAGE3C_PASSWORD!;
if (!password) throw new Error("STAGE3C_PASSWORD is required");
const evidence = resolve(process.env.FORTERIA_STAGE3C_EVIDENCE!, locale);
const otherLocale = locale === "ru" ? "en" : "ru";

function watch(page: Page) {
  const errors: string[] = [];
  const failed: string[] = [];
  page.on("console", (message) => {
    const text = message.text();
    if (
      message.type() === "warning" &&
      /\[intlify\]|missing|translation/i.test(text)
    )
      errors.push(text);
    if (
      message.type() === "error" &&
      !text.includes("401 (Unauthorized)") &&
      !text.includes("404 (Not Found)")
    )
      errors.push(text);
  });
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("response", (response) => {
    const path = new URL(response.url()).pathname;
    if (
      response.status() >= 500 ||
      (response.status() === 404 &&
        /\.(?:js|css|svg|png|ico|webmanifest)$/.test(path))
    )
      failed.push(`${response.status()} ${response.url()}`);
  });
  return { errors, failed };
}

async function screenshot(page: Page, name: string) {
  await mkdir(evidence, { recursive: true });
  await page.screenshot({
    path: resolve(evidence, `${name}.png`),
    fullPage: true,
  });
}

async function login(page: Page, username = fixture.owner, expected = locale) {
  await page.goto("/login");
  await page.getByLabel(trFor(expected, "auth.loginOrEmail")).fill(username);
  await page
    .getByLabel(trFor(expected, "auth.password"), { exact: true })
    .fill(password);
  await page
    .getByRole("button", { name: trFor(expected, "auth.login"), exact: true })
    .click();
  await expect(
    page.getByRole("heading", {
      name: trFor(expected, "auth.welcome", { name: username }),
    }),
  ).toBeVisible();
}

async function logout(page: Page, expected = locale) {
  await page.locator(".user-summary").click();
  await page
    .getByRole("button", { name: trFor(expected, "auth.logout"), exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: trFor(expected, "auth.loginTitle") }),
  ).toBeVisible();
}

async function openGlobalMenu(page: Page, expected = locale) {
  const trigger = page.getByRole("button", {
    name: trFor(expected, "navigation.openMenu"),
  });
  await trigger.click();
  await expect(trigger).toHaveAttribute("aria-expanded", "true");
  return trigger;
}

async function selectLocale(
  page: Page,
  selected: "ru" | "en",
  keyboard = false,
) {
  const label = trFor(
    selected,
    selected === "ru" ? "language.russian" : "language.english",
  );
  const current = selected === "ru" ? "en" : "ru";
  const currentLabel = trFor(
    current,
    current === "ru" ? "language.russian" : "language.english",
  );
  const currentName = trFor(current, "language.switchTo", {
    language: currentLabel,
  });
  if (keyboard) {
    await page.getByRole("radio", { name: currentName, exact: true }).focus();
    await page.keyboard.press(selected === "en" ? "ArrowRight" : "ArrowLeft");
  } else {
    const name = trFor(current, "language.switchTo", { language: label });
    await page.getByRole("radio", { name, exact: true }).click();
  }
  await expect(page.locator("html")).toHaveAttribute("lang", selected);
}

async function expectWithinViewport(page: Page, selector: string) {
  const bounds = await page.locator(selector).boundingBox();
  const viewport = page.viewportSize();
  expect(bounds).not.toBeNull();
  expect(bounds!.x).toBeGreaterThanOrEqual(0);
  expect(bounds!.y).toBeGreaterThanOrEqual(0);
  expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(viewport!.width + 1);
  expect(bounds!.y + bounds!.height).toBeLessThanOrEqual(viewport!.height + 1);
  return bounds!;
}

async function expectNoOverflow(page: Page) {
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth,
    ),
  ).toBe(false);
}

test("global Menu, keyboard model, user language control and persistence", async ({
  page,
}) => {
  await installLocale(page);
  const { errors, failed } = watch(page);
  await page.setViewportSize({ width: 1281, height: 688 });
  await login(page);
  await expect(page.locator(".app-header .top-navigation")).toHaveCount(0);
  await expect(page.locator("#global-menu-navigation")).toBeHidden();
  await expect(
    page.locator(".app-header__left > a[href='/projects']"),
  ).toHaveCount(0);
  await expect(
    page.locator(".app-header__left > a[href='/groups']"),
  ).toHaveCount(0);
  await screenshot(page, "menu-closed-1281x688");

  const trigger = await openGlobalMenu(page);
  const navigation = page.locator("#global-menu-navigation");
  await expect(
    navigation.getByRole("link", { name: tr("common.projects"), exact: true }),
  ).toBeVisible();
  await expect(
    navigation.getByRole("link", { name: tr("common.groups"), exact: true }),
  ).toBeVisible();
  await expectWithinViewport(page, "#global-menu-navigation");
  await screenshot(page, "menu-open-1281x688");
  await navigation
    .getByRole("link", { name: tr("common.projects"), exact: true })
    .click();
  await expect(page).toHaveURL(/\/projects$/);
  await expect(navigation).toBeHidden();
  await openGlobalMenu(page);
  await expect(
    navigation.getByRole("link", { name: tr("common.projects"), exact: true }),
  ).toHaveClass(/router-link-active/);
  await navigation
    .getByRole("link", { name: tr("common.groups"), exact: true })
    .click();
  await expect(page).toHaveURL(/\/groups$/);
  await openGlobalMenu(page);
  await expect(
    navigation.getByRole("link", { name: tr("common.groups"), exact: true }),
  ).toHaveClass(/router-link-active/);

  await trigger.focus();
  await page.keyboard.press("ArrowDown");
  await expect(
    navigation.getByRole("link", { name: tr("common.projects"), exact: true }),
  ).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await expect(
    navigation.getByRole("link", { name: tr("common.groups"), exact: true }),
  ).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(trigger).toBeFocused();
  await expect(trigger).toHaveAttribute("aria-expanded", "false");
  await trigger.click();
  await page.locator("#main-content").click({ position: { x: 500, y: 20 } });
  await expect(navigation).toBeHidden();

  await page.goto(`/${fixture.project_path}`);
  await expect(page.locator("#context-sidebar")).toBeVisible();
  await openGlobalMenu(page);
  await expect(navigation).toBeVisible();
  await expect(page.locator("#context-sidebar")).toBeVisible();
  await page.keyboard.press("Escape");
  await page.locator(".user-summary").click();
  await selectLocale(page, otherLocale, true);
  await expect(
    page.getByRole("heading", {
      name: trFor(otherLocale, "repository.commitsFor", { ref: "main" }),
    }),
  ).toHaveCount(0);
  await expect(page.locator(".user-menu details, .user-menu")).toBeVisible();
  await expect(page.locator(".user-menu__popover")).toBeVisible();
  await expect(page.locator(".user-summary")).toHaveAttribute(
    "aria-label",
    trFor(otherLocale, "navigation.userMenu"),
  );
  await expect(page).toHaveTitle(
    `${trFor(otherLocale, "app.titleProject")} | Forteria`,
  );
  await expect(page.locator(".context-navigation")).toContainText(
    trFor(otherLocale, "navigation.overviewProject"),
  );
  await screenshot(page, `user-language-${otherLocale}-1281x688`);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", otherLocale);
  await expect(page.locator(".context-navigation")).toContainText(
    trFor(otherLocale, "navigation.overviewProject"),
  );
  await logout(page, otherLocale);
  await expect(page.locator("html")).toHaveAttribute("lang", otherLocale);
  await screenshot(page, `auth-language-${otherLocale}-1281x688`);
  await login(page, fixture.owner, otherLocale);
  await expect(page.locator("html")).toHaveAttribute("lang", otherLocale);
  await page.locator(".user-summary").click();
  await selectLocale(page, locale);
  await expectNoRawKeys(page);
  expect(errors).toEqual([]);
  expect(failed).toEqual([]);
});

test("auth switch shares locale state and invalid storage safely falls back to RU", async ({
  page,
}) => {
  await installLocale(page);
  const { errors, failed } = watch(page);
  await page.goto("/login");
  await selectLocale(page, otherLocale);
  await expect(
    page.getByRole("heading", { name: trFor(otherLocale, "auth.loginTitle") }),
  ).toBeVisible();
  await page.goto("/register");
  await expect(
    page.getByRole("heading", { name: trFor(otherLocale, "auth.register") }),
  ).toBeVisible();
  await page.reload();
  await expect(
    page.getByRole("heading", { name: trFor(otherLocale, "auth.register") }),
  ).toBeVisible();
  await page.evaluate(() =>
    window.localStorage.setItem("forteria.locale", "invalid-locale"),
  );
  await page.reload();
  await expect(
    page.getByRole("heading", { name: trFor("ru", "auth.register") }),
  ).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "ru");
  expect(await page.evaluate(() => Object.keys(window.localStorage))).toEqual([
    "forteria.locale",
  ]);
  await expectNoRawKeys(page, "ru");
  expect(errors).toEqual([]);
  expect(failed).toEqual([]);
});

test("complete localized user flow with real groups, project, repository and settings", async ({
  page,
}) => {
  await installLocale(page);
  const { errors, failed } = watch(page);
  await page.setViewportSize({ width: 1440, height: 1000 });
  const suffix = `${locale}${Date.now()}`;
  const username = `s3c${suffix}`.toLowerCase();
  const rootPath = `root-${suffix}`.toLowerCase();
  const subgroupPath = `nested-${suffix}`.toLowerCase();
  const projectPath = `project-${suffix}`.toLowerCase();
  await page.goto("/register");
  await page.getByLabel(tr("auth.displayName")).fill(username);
  await page.getByLabel("Username", { exact: true }).fill(username);
  await page
    .getByLabel("Email", { exact: true })
    .fill(`${username}@example.invalid`);
  await page.getByLabel(tr("auth.password"), { exact: true }).fill(password);
  await page
    .getByRole("button", { name: tr("auth.registerAction"), exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: tr("auth.welcome", { name: username }) }),
  ).toBeVisible();
  await expect(page).toHaveTitle(`${tr("app.titleHome")} | Forteria`);

  await page.goto("/groups/new");
  const groupNameInput = page.locator("#group-name");
  await expect(groupNameInput).toHaveAttribute(
    "placeholder",
    tr("groups.namePlaceholder"),
  );
  await expect(groupNameInput).toHaveAttribute(
    "placeholder",
    locale === "ru" ? "Платформа" : "Platform",
  );
  await screenshot(page, "group-create-placeholder-1440");
  await page.evaluate(() => {
    document.body.dataset.stage3cOpenForm = "groups-new";
  });
  await page.locator(".user-summary").click();
  await selectLocale(page, otherLocale);
  await expect(groupNameInput).toHaveAttribute(
    "placeholder",
    trFor(otherLocale, "groups.namePlaceholder"),
  );
  await expect(page.locator("body")).toHaveAttribute(
    "data-stage3c-open-form",
    "groups-new",
  );
  await screenshot(page, `group-create-placeholder-${otherLocale}-1440`);
  await page.locator(".user-summary").click();
  await page.locator(".user-summary").click();
  await selectLocale(page, locale);
  await expect(groupNameInput).toHaveAttribute(
    "placeholder",
    tr("groups.namePlaceholder"),
  );
  await expect(page).toHaveURL(/\/groups\/new$/);
  await page.locator(".user-summary").click();
  await groupNameInput.fill(`Root ${suffix}`);
  await page.getByLabel("Path", { exact: true }).fill(rootPath);
  await page
    .getByRole("button", { name: tr("common.createGroup"), exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: `Root ${suffix}`, exact: true }),
  ).toBeVisible();
  await page.getByTestId("new-subgroup-button").click();
  await page
    .getByLabel(tr("common.name"), { exact: true })
    .fill(`Nested ${suffix}`);
  await page.getByLabel("Path", { exact: true }).fill(subgroupPath);
  await page
    .getByRole("button", { name: tr("common.createGroup"), exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: `Nested ${suffix}`, exact: true }),
  ).toBeVisible();
  await page.getByTestId("new-project-button").click();
  await expect(page.getByTestId("project-namespace-selector")).not.toHaveValue(
    "0",
  );
  const projectNameInput = page.getByLabel(tr("projects.name"));
  await expect(projectNameInput).toHaveAttribute(
    "placeholder",
    tr("projects.namePlaceholder"),
  );
  if (locale === "ru") {
    await expect(projectNameInput).toHaveAttribute("placeholder", "Демо");
    await expect(projectNameInput).not.toHaveAttribute("placeholder", "Demo");
  } else {
    await expect(projectNameInput).toHaveAttribute("placeholder", "Demo");
  }
  await screenshot(page, "project-create-placeholder-1440");
  await projectNameInput.fill(`Project ${suffix}`);
  await page.getByLabel(tr("projects.path")).fill(projectPath);
  await page
    .getByRole("button", { name: tr("common.createProject"), exact: true })
    .click();
  await expect(
    page.getByText(tr("projects.created"), { exact: true }),
  ).toBeVisible();
  await page.getByRole("link", { name: tr("projects.backToGroup") }).click();
  await page
    .getByRole("navigation", { name: tr("navigation.breadcrumbs") })
    .getByRole("link", { name: `Root ${suffix}`, exact: true })
    .click();
  const subgroupRow = page
    .locator(".group-tree-row")
    .filter({ hasText: `Nested ${suffix}` });
  await expect(subgroupRow).toBeVisible();
  await subgroupRow
    .getByRole("button", {
      name: tr("groups.showChildren", { name: `Nested ${suffix}` }),
    })
    .click();
  await expect(
    page.locator(".group-tree-row").filter({ hasText: `Project ${suffix}` }),
  ).toBeVisible();

  await page.goto("/projects");
  await page.getByLabel(tr("projects.searchLabel")).fill(`Project ${suffix}`);
  await page
    .getByRole("button", { name: tr("common.search"), exact: true })
    .click();
  await expect(
    page.getByText(`Project ${suffix}`, { exact: true }),
  ).toBeVisible();
  await page
    .getByRole("link", { name: new RegExp(`Project ${suffix}`) })
    .click();
  await expect(
    page.getByRole("heading", { name: tr("repository.emptyTitle") }),
  ).toBeVisible();
  await page.goto(
    `/${rootPath}/${subgroupPath}/${projectPath}/-/settings/general`,
  );
  await page
    .getByLabel(tr("settings.description"))
    .fill(`Localized ${locale} settings`);
  await page
    .getByRole("button", { name: tr("common.save"), exact: true })
    .click();
  await expect(
    page.getByText(tr("common.saved"), { exact: true }),
  ).toBeVisible();

  await page.goto(`/${fixture.project_path}`);
  await expect(
    page.locator(".tree-row").filter({ hasText: "README.md" }),
  ).toBeVisible();
  await expect(page.locator(".markdown-body")).toContainText("Stage 3C");
  await page.goto(
    `/${fixture.project_path}/-/tree/feature/nested/docs?ref_type=heads`,
  );
  await expect(
    page.locator(".tree-row").filter({ hasText: "file.txt" }),
  ).toBeVisible();
  await page.locator(".tree-row").filter({ hasText: "file.txt" }).click();
  await expect(page.locator(".blob-code")).toContainText(
    "Stage 3C nested file",
  );
  await page.locator(".ref-dropdown summary").click();
  await page.getByLabel(tr("repository.refSearch")).fill("release");
  await page.getByRole("link", { name: "release/v1", exact: true }).click();
  await expect(page).toHaveURL(/ref_type=tags/);
  await page.goto(`/${fixture.project_path}/-/commits/main`);
  await expect(page.locator(".commit-title").first()).toBeVisible();
  await page.locator(".commit-title").first().click();
  await expect(page.locator(".commit-details")).toContainText(
    tr("repository.fullSha"),
  );
  await expect(page.locator(".commit-message")).not.toBeEmpty();
  await expectNoRawKeys(page);
  await logout(page);
  expect(errors).toEqual([]);
  expect(failed).toEqual([]);
});

test("responsive Menu, popovers and centered home actions", async ({
  page,
}) => {
  await installLocale(page);
  const { errors, failed } = watch(page);
  const measurements: {
    width: number;
    height: number;
    homeCenterDeltaPx?: number;
    menu?: { x: number; y: number; width: number; height: number };
    userPopover?: { x: number; y: number; width: number; height: number };
    horizontalOverflow: boolean;
  }[] = [];
  for (const [width, height] of [
    [375, 812],
    [768, 900],
    [1024, 900],
    [1281, 688],
    [1440, 1000],
  ]) {
    await page.setViewportSize({ width, height });
    await page.goto("/");
    await expect(page.locator(".home-actions")).toBeVisible();
    const delta = await page.evaluate(() => {
      const hero = document
        .querySelector(".home-page")!
        .getBoundingClientRect();
      const actions = document
        .querySelector(".home-actions")!
        .getBoundingClientRect();
      return Math.abs(
        hero.left + hero.width / 2 - (actions.left + actions.width / 2),
      );
    });
    expect(delta).toBeLessThanOrEqual(2);
    await expectNoOverflow(page);
    await openGlobalMenu(page);
    const menu = await expectWithinViewport(page, "#global-menu-navigation");
    measurements.push({
      width,
      height,
      homeCenterDeltaPx: delta,
      menu,
      horizontalOverflow: false,
    });
    await page.keyboard.press("Escape");
  }
  await login(page);
  for (const width of [375, 768, 1024, 1281, 1440]) {
    await page.setViewportSize({ width, height: width === 1281 ? 688 : 900 });
    await page.locator(".user-summary").click();
    await expect(page.locator(".user-menu__popover")).toBeVisible();
    const userPopover = await expectWithinViewport(page, ".user-menu__popover");
    await expectNoOverflow(page);
    measurements.push({
      width,
      height: width === 1281 ? 688 : 900,
      userPopover,
      horizontalOverflow: false,
    });
    await page.locator(".user-summary").click();
  }
  await writeFile(
    resolve(evidence, "responsive-measurements.json"),
    `${JSON.stringify({ locale, measurements }, null, 2)}\n`,
  );
  await screenshot(page, "responsive-final-1440");
  expect(errors).toEqual([]);
  expect(failed).toEqual([]);
});
