import { expect, test, type Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { mkdir } from "node:fs/promises";
import { resolve } from "node:path";
import { installLocale, locale, tr } from "../locale";
import { fixtureName, fixturePath, registerResource } from "./fixture-registry";

const otherLocale = locale === "ru" ? "en" : "ru";

const fixture = JSON.parse(
  readFileSync(process.env.FORTERIA_STAGE3B_FIXTURE!, "utf8"),
) as {
  root_id: number;
  agents_id: number;
  adapters_id: number;
  secret_parent_id: number;
  secret_child_id: number;
  secret_project_id: number;
  root_path: string;
  agents_path: string;
  adapters_path: string;
  sibling_path: string;
  private_path: string;
  secret_parent_path: string;
  secret_child_path: string;
  secret_project_path: string;
  paging_path: string;
  project_path: string;
  adapters_project_path: string;
  owner: string;
  developer: string;
  reporter: string;
  nestedguest: string;
  nestedowner: string;
  projectguest: string;
  disabled_url: string;
};
const password = process.env.STAGE3B_PASSWORD!;
if (!password) throw new Error("STAGE3B_PASSWORD is required");
const evidence = resolve(process.env.FORTERIA_STAGE3B_EVIDENCE!);

function watch(page: Page) {
  const errors: string[] = [];
  const failed: string[] = [];
  page.on("console", (message) => {
    if (
      message.type() === "error" &&
      !message.text().includes("401 (Unauthorized)") &&
      !message.text().includes("404 (Not Found)")
    )
      errors.push(message.text());
  });
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("response", (response) => {
    if (response.status() >= 500)
      failed.push(`${response.status()} ${response.url()}`);
  });
  return { errors, failed };
}

async function screenshot(page: Page, name: string) {
  const body = await page.locator("body").innerText();
  for (const stem of [
    "Created root repository",
    "Created subgroup",
    "Created agents repository",
    "Partial nested repository",
  ]) {
    expect(body).not.toContain(`${stem} ${otherLocale}-`);
  }
  for (const stem of [
    "created-root",
    "created-subgroup",
    "created-agents",
    "partial-nested-repository",
  ]) {
    expect(body).not.toContain(`${stem}-${otherLocale}-`);
  }
  await mkdir(evidence, { recursive: true });
  await page.screenshot({
    path: resolve(evidence, `${name}-${locale}.png`),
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

async function login(page: Page, username: string) {
  await page.goto("/login");
  await page.getByLabel(tr("auth.loginOrEmail")).fill(username);
  await page.getByLabel(tr("auth.password"), { exact: true }).fill(password);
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

function row(page: Page, name: string) {
  return page.locator(".group-tree-row").filter({
    has: page.getByRole("link", { name, exact: true }),
  });
}

async function expand(page: Page, name: string) {
  await row(page, name)
    .getByRole("button", {
      name: tr("groups.showChildren", { name }),
      exact: true,
    })
    .click();
}

async function expectHomeCentered(page: Page, single: boolean) {
  const hero = page.locator(".home-page");
  const actions = page.locator(".home-actions");
  await expect(hero).toBeVisible();
  await expect(actions).toBeVisible();
  await expect(
    actions.getByRole("link", { name: tr("auth.login"), exact: true }),
  ).toBeVisible();
  await expect(
    actions.getByRole("link", { name: tr("auth.registerAction"), exact: true }),
  ).toHaveCount(single ? 0 : 1);
  const delta = await page.evaluate(() => {
    const heroRect = document
      .querySelector(".home-page")!
      .getBoundingClientRect();
    const actionRect = document
      .querySelector(".home-actions")!
      .getBoundingClientRect();
    return Math.abs(
      heroRect.left +
        heroRect.width / 2 -
        (actionRect.left + actionRect.width / 2),
    );
  });
  expect(delta).toBeLessThanOrEqual(2);
  await expectNoOverflow(page);
}

test("home actions are centered with registration enabled and disabled", async ({
  page,
}) => {
  await installLocale(page);
  const { errors, failed } = watch(page);
  for (const width of [1440, 375]) {
    await page.setViewportSize({ width, height: 1000 });
    await page.goto("/");
    await expectHomeCentered(page, false);
    await screenshot(page, `home-${width}`);
    await page.goto(`${fixture.disabled_url}/`);
    await expectHomeCentered(page, true);
    await screenshot(page, `home-single-${width}`);
  }
  expect(errors).toEqual([]);
  expect(failed).toEqual([]);
});

test("owner creates resources and uses a cached multi-level tree, search and pagination", async ({
  page,
}) => {
  await installLocale(page);
  const { errors, failed } = watch(page);
  await page.setViewportSize({ width: 1440, height: 1000 });
  await login(page, fixture.owner);
  await page.goto(`/groups/${fixture.root_path}`);
  await expect(
    page.getByRole("heading", { name: "EPD", exact: true }),
  ).toBeVisible();
  await expect(page.getByTestId("new-subgroup-button")).toBeVisible();
  await expect(page.getByTestId("new-project-button")).toBeVisible();
  await page
    .getByRole("button", {
      name: tr("common.copyGroupId", { id: fixture.root_id }),
    })
    .click();
  await expect(
    page.getByText(tr("common.groupIdCopied"), { exact: true }),
  ).toBeVisible();
  await screenshot(page, "root-group-1440");

  await expand(page, "Agents");
  await expect(row(page, "Adapters")).toBeVisible();
  await expect(row(page, "Agents repository")).toBeVisible();
  await expand(page, "Adapters");
  await expect(row(page, "Adapters repository")).toBeVisible();
  await expect(row(page, "Sibling repository")).toHaveCount(0);
  await screenshot(page, "expanded-tree-1440");
  await row(page, "Agents")
    .getByRole("button", {
      name: tr("groups.hideChildren", { name: "Agents" }),
      exact: true,
    })
    .click();
  await expand(page, "Agents");
  await expect(row(page, "Adapters repository")).toBeVisible();

  await page.getByTestId("new-project-button").click();
  await expect(page.getByTestId("project-namespace-selector")).toHaveValue(
    String(fixture.root_id),
  );
  await screenshot(page, "project-create-namespace-1440");
  const createdRootName = fixtureName("Created root repository");
  const createdRootPath = fixturePath("created-root");
  await page.getByLabel(tr("projects.name")).fill(createdRootName);
  await page.getByLabel(tr("projects.path")).fill(createdRootPath);
  await page
    .getByRole("button", { name: tr("common.createProject"), exact: true })
    .click();
  await expect(
    page.getByText(
      tr("common.repositoryState", { state: tr("repositoryStates.ready") }),
    ),
  ).toBeVisible();
  await registerResource(
    page,
    "project",
    `${fixture.root_path}/${createdRootPath}`,
  );
  await page.getByRole("link", { name: tr("projects.backToGroup") }).click();
  await expect(row(page, createdRootName)).toBeVisible();

  await page.goto(`/groups/${fixture.agents_path}`);
  await page.getByTestId("new-subgroup-button").click();
  await expect(page.getByLabel(tr("groups.parent"))).toHaveValue(
    String(fixture.agents_id),
  );
  const createdSubgroupName = fixtureName("Created subgroup");
  const createdSubgroupPath = fixturePath("created-subgroup");
  await page
    .getByLabel(tr("common.name"), { exact: true })
    .fill(createdSubgroupName);
  await page.getByLabel("Path", { exact: true }).fill(createdSubgroupPath);
  await page
    .getByRole("button", { name: tr("common.createGroup"), exact: true })
    .click();
  await expect(
    page.getByRole("heading", {
      name: createdSubgroupName,
      exact: true,
    }),
  ).toBeVisible();
  await registerResource(
    page,
    "group",
    `${fixture.agents_path}/${createdSubgroupPath}`,
  );
  await page.goto(`/groups/${fixture.agents_path}`);
  await expect(row(page, createdSubgroupName)).toBeVisible();
  await screenshot(page, "nested-group-1440");

  await page.getByTestId("new-project-button").click();
  await expect(page.getByTestId("project-namespace-selector")).toHaveValue(
    String(fixture.agents_id),
  );
  const createdAgentsName = fixtureName("Created agents repository");
  const createdAgentsPath = fixturePath("created-agents");
  await page.getByLabel(tr("projects.name")).fill(createdAgentsName);
  await page.getByLabel(tr("projects.path")).fill(createdAgentsPath);
  await page
    .getByRole("button", { name: tr("common.createProject"), exact: true })
    .click();
  await expect(
    page.getByText(
      tr("common.repositoryState", { state: tr("repositoryStates.ready") }),
    ),
  ).toBeVisible();
  await registerResource(
    page,
    "project",
    `${fixture.agents_path}/${createdAgentsPath}`,
  );
  await page.getByRole("link", { name: tr("projects.backToGroup") }).click();
  await expect(row(page, createdAgentsName)).toBeVisible();

  await page.goto(`/groups/${fixture.root_path}`);
  await page.route("**/api/v4/groups/*/children?**", async (route) => {
    const search = new URL(route.request().url()).searchParams.get("search");
    if (search === "Root repository")
      await new Promise((done) => setTimeout(done, 800));
    if (search === "Adapters repository")
      await new Promise((done) => setTimeout(done, 50));
    await route.continue();
  });
  const search = page.getByLabel(tr("groups.search"));
  const staleRequest = page.waitForRequest((request) =>
    request.url().includes("search=Root+repository"),
  );
  await search.fill("Root repository");
  await staleRequest;
  await search.fill("Adapters repository");
  await expect(row(page, "Adapters repository")).toBeVisible();
  await page.waitForTimeout(1000);
  await expect(row(page, "Adapters repository")).toBeVisible();
  await expect(row(page, "Root repository")).toHaveCount(0);
  await page.unroute("**/api/v4/groups/*/children?**");
  await search.fill("");
  await expect(row(page, "Agents")).toBeVisible();

  await page.goto(`/groups/${fixture.paging_path}`);
  await expect(page.locator(".group-tree-row")).toHaveCount(20);
  await page
    .getByRole("button", { name: tr("common.next"), exact: true })
    .click();
  await expect(row(page, "Page 20")).toBeVisible();
  await expect(page.locator(".group-tree-row")).toHaveCount(1);
  await page
    .getByRole("button", { name: tr("common.previous"), exact: true })
    .click();
  await expect(row(page, "Page 00")).toBeVisible();
  await expect(page.locator(".group-tree-row")).toHaveCount(20);

  await page.goto(
    `/${fixture.root_path}/${createdRootPath}/-/settings/general`,
  );
  await page
    .getByRole("button", { name: tr("settings.deleteProject"), exact: true })
    .click();
  await page
    .getByLabel(tr("settings.fullPath"), { exact: true })
    .fill(`${fixture.root_path}/${createdRootPath}`);
  await page
    .getByRole("button", { name: tr("settings.deleteForever"), exact: true })
    .click();
  await expect(page).toHaveURL(/\/projects$/);
  await page.goto(`/groups/${fixture.root_path}`);
  await expect(row(page, createdRootName)).toHaveCount(0);
  await expectNoOverflow(page);
  expect(errors).toEqual([]);
  expect(failed).toEqual([]);
});

test("group, project and repository breadcrumbs survive navigation and rename", async ({
  page,
}) => {
  await installLocale(page);
  const { errors, failed } = watch(page);
  await page.setViewportSize({ width: 1440, height: 1000 });
  await login(page, fixture.owner);
  await page.goto(`/groups/${fixture.adapters_path}`);
  const groupCrumbs = page.getByRole("navigation", {
    name: tr("navigation.breadcrumbs"),
  });
  await expect(groupCrumbs.getByRole("link", { name: "EPD" })).toHaveAttribute(
    "href",
    `/groups/${fixture.root_path}`,
  );
  await expect(
    groupCrumbs.getByRole("link", { name: "Agents" }),
  ).toHaveAttribute("href", `/groups/${fixture.agents_path}`);
  await expect(
    groupCrumbs.getByText("Adapters", { exact: true }),
  ).toBeVisible();
  await groupCrumbs.getByRole("link", { name: "Agents" }).click();
  await expect(page).toHaveURL(new RegExp(`/groups/${fixture.agents_path}$`));
  await page.reload();
  await expect(
    page.getByRole("heading", { name: "Agents", exact: true }),
  ).toBeVisible();
  await page.goBack();
  await expect(
    page.getByRole("heading", { name: "Adapters", exact: true }),
  ).toBeVisible();
  await page.goForward();
  await expect(
    page.getByRole("heading", { name: "Agents", exact: true }),
  ).toBeVisible();

  await page.goto(`/${fixture.adapters_project_path}`);
  await expect(
    page.locator("#project-title").filter({ hasText: "Adapters repository" }),
  ).toBeVisible();
  const projectCrumbs = page.getByRole("navigation", {
    name: tr("navigation.projectBreadcrumbs"),
  });
  await expect(projectCrumbs.getByRole("link", { name: "EPD" })).toBeVisible();
  await expect(
    projectCrumbs.getByRole("link", { name: "Agents" }),
  ).toBeVisible();
  await expect(
    projectCrumbs.getByRole("link", { name: "Adapters" }),
  ).toBeVisible();
  await screenshot(page, "project-overview-1440");

  const encodedProject = fixture.adapters_project_path
    .split("/")
    .map(encodeURIComponent)
    .join("/");
  await page.goto(
    `/${encodedProject}/-/tree/feature/nested/docs?ref_type=heads`,
  );
  await expect(
    page.locator(".tree-row").filter({ hasText: "nested" }),
  ).toBeVisible();
  await screenshot(page, "repository-tree-breadcrumbs-1440");
  await page.goto(
    `/${encodedProject}/-/blob/feature/nested/docs/nested/file.txt?ref_type=heads`,
  );
  await expect(
    page.getByText("Stage 3B nested file", { exact: true }),
  ).toBeVisible();
  const repositoryCrumbs = page.getByRole("navigation", {
    name: tr("navigation.repositoryPath"),
  });
  await repositoryCrumbs
    .getByRole("link", { name: "docs", exact: true })
    .click();
  await expect(page).toHaveURL(
    new RegExp("/-/tree/feature/nested/docs\\?ref_type=heads$"),
  );
  const unicode = "unicode/файл # 100%.txt"
    .split("/")
    .map(encodeURIComponent)
    .join("/");
  await page.goto(
    `/${encodedProject}/-/blob/feature/nested/${unicode}?ref_type=heads`,
  );
  await expect(
    page.getByText("Unicode и пробелы 100% # ?", { exact: true }),
  ).toBeVisible();
  await page.reload();
  await expect(page.locator(".blob-line-number").first()).toHaveText("1");
  await page.goto(`/${encodedProject}/-/tree/refs/review-hidden/secret`);
  await expect(
    page.getByText(tr("errors.repositoryObjectNotFound"), { exact: false }),
  ).toBeVisible();

  await page.goto(`/groups/${fixture.agents_path}/settings`);
  await screenshot(page, "group-settings-1440");
  await page.goto(`/${fixture.project_path}/-/settings/general`);
  await expect(
    page.getByLabel(tr("settings.projectName"), { exact: true }),
  ).toBeVisible();
  await screenshot(page, "project-settings-1440");

  await page.goto(`/groups/${fixture.agents_path}/settings`);
  await page.getByLabel("Path", { exact: true }).fill("agents-renamed");
  await page.getByRole("button", { name: tr("common.save") }).click();
  await expect(page).toHaveURL(/\/groups\/epd\/agents-renamed\/settings$/);
  await expect(
    page.getByText(tr("common.saved"), { exact: true }),
  ).toBeVisible();
  await page.goto("/groups/epd/agents-renamed/adapters");
  const renamedCrumbs = page.getByRole("navigation", {
    name: tr("navigation.breadcrumbs"),
  });
  await expect(
    renamedCrumbs.getByRole("link", { name: "Agents", exact: true }),
  ).toHaveAttribute("href", "/groups/epd/agents-renamed");
  await page.goto("/groups/epd/agents/adapters");
  await expect(
    page.getByText(tr("errors.groupNotFound"), { exact: false }),
  ).toBeVisible();
  await page.goto("/groups/epd/agents-renamed/settings");
  await page.getByLabel("Path", { exact: true }).fill("agents");
  await page.getByRole("button", { name: tr("common.save") }).click();
  await expect(page).toHaveURL(/\/groups\/epd\/agents\/settings$/);
  await expectNoOverflow(page);
  expect(errors).toEqual([]);
  expect(failed).toEqual([]);
});

test("role-aware controls, mobile drawer and leave group remain functional", async ({
  page,
}) => {
  await installLocale(page);
  const { errors, failed } = watch(page);
  await page.setViewportSize({ width: 1440, height: 1000 });
  await login(page, fixture.developer);
  await page.goto(`/groups/${fixture.agents_path}`);
  await expect(page.getByTestId("new-project-button")).toBeVisible();
  await expect(page.getByTestId("new-subgroup-button")).toHaveCount(0);
  await logout(page);

  await login(page, fixture.reporter);
  await page.goto(`/groups/${fixture.root_path}`);
  await expect(page.getByTestId("new-project-button")).toHaveCount(0);
  await expect(page.getByTestId("new-subgroup-button")).toHaveCount(0);
  await page.setViewportSize({ width: 375, height: 1000 });
  const csrfRestored = page.waitForResponse(
    (response) =>
      response.url().endsWith("/auth/csrf") && response.status() === 200,
  );
  await page.reload();
  await csrfRestored;
  await page
    .getByRole("button", { name: tr("navigation.openContext") })
    .click();
  await expect(page.locator("#context-sidebar")).toHaveClass(
    /context-sidebar--open/,
  );
  expect(
    await page.evaluate(() =>
      Boolean(document.activeElement?.closest("#context-sidebar")),
    ),
  ).toBe(true);
  await page.keyboard.press("Tab");
  expect(
    await page.evaluate(() =>
      Boolean(document.activeElement?.closest("#context-sidebar")),
    ),
  ).toBe(true);
  await page.keyboard.press("Escape");
  await expect(page.locator("#context-sidebar")).not.toHaveClass(
    /context-sidebar--open/,
  );
  await expect(
    page.getByRole("button", { name: tr("navigation.openContext") }),
  ).toBeFocused();
  await screenshot(page, "mobile-group-375");
  await expand(page, "Agents");
  await expand(page, "Adapters");
  await expect(row(page, "Adapters repository")).toBeVisible();
  await screenshot(page, "mobile-expanded-tree-375");
  await expectNoOverflow(page);

  page.once("dialog", (dialog) => dialog.accept());
  await page
    .getByRole("button", { name: tr("groups.leave"), exact: true })
    .click();
  await expect(page).toHaveURL(/\/groups$/);
  expect(errors).toEqual([]);
  expect(failed).toEqual([]);
});

test("partial namespace chains stay safe and New project crumbs follow selection", async ({
  page,
}) => {
  await installLocale(page);
  const { errors, failed } = watch(page);
  const unauthorizedRequests: string[] = [];
  page.on("request", (request) => {
    const path = new URL(request.url()).pathname;
    if (path === `/api/v4/groups/${fixture.secret_parent_id}`)
      unauthorizedRequests.push(request.url());
  });
  await page.setViewportSize({ width: 1440, height: 1000 });

  await login(page, fixture.nestedguest);
  await page.goto(`/groups/${fixture.secret_child_path}`);
  const groupCrumbs = page.getByRole("navigation", {
    name: tr("navigation.breadcrumbs"),
  });
  await expect(
    groupCrumbs.getByRole("link", { name: "EPD", exact: true }),
  ).toHaveAttribute("href", `/groups/${fixture.root_path}`);
  await expect(
    groupCrumbs.getByRole("link", { name: "Secret Parent", exact: true }),
  ).toHaveCount(0);
  await expect(
    groupCrumbs.getByText("Secret Parent", { exact: true }),
  ).toHaveCount(0);
  await expect(groupCrumbs.getByText("…", { exact: true })).toBeVisible();
  await expect(
    groupCrumbs.getByText("Secret Child", { exact: true }),
  ).toBeVisible();
  await expect(
    groupCrumbs.getByRole("link", { name: "Secret Child", exact: true }),
  ).toHaveCount(0);
  await screenshot(page, "partial-access-group-1440");
  expect(unauthorizedRequests).toEqual([]);

  await logout(page);
  await login(page, fixture.projectguest);
  await page.goto(`/${fixture.secret_project_path}`);
  const projectCrumbs = page.getByRole("navigation", {
    name: tr("navigation.projectBreadcrumbs"),
  });
  await expect(
    projectCrumbs.getByRole("link", { name: "EPD", exact: true }),
  ).toBeVisible();
  await expect(projectCrumbs.getByText("…", { exact: true })).toBeVisible();
  await expect(
    projectCrumbs.getByRole("link", { name: "Secret Parent", exact: true }),
  ).toHaveCount(0);
  await expect(
    projectCrumbs.getByRole("link", { name: "Secret Child", exact: true }),
  ).toHaveCount(0);
  await expect(
    projectCrumbs.getByText("Secret repository", { exact: true }),
  ).toBeVisible();
  await screenshot(page, "partial-access-project-1440");
  expect(unauthorizedRequests).toEqual([]);

  await logout(page);
  await login(page, fixture.nestedowner);
  await page.goto(`/groups/${fixture.secret_child_path}`);
  await page.getByTestId("new-project-button").click();
  await expect(page.getByTestId("project-namespace-selector")).toHaveValue(
    String(fixture.secret_child_id),
  );
  const partialCreateCrumbs = page.getByRole("navigation", {
    name: tr("navigation.breadcrumbs"),
  });
  await expect(
    partialCreateCrumbs.getByRole("link", { name: "EPD", exact: true }),
  ).toBeVisible();
  await expect(
    partialCreateCrumbs.getByText("…", { exact: true }),
  ).toBeVisible();
  await expect(
    partialCreateCrumbs.getByText("Secret Parent", { exact: true }),
  ).toHaveCount(0);
  await expect(
    partialCreateCrumbs.getByText("Secret Child", { exact: true }),
  ).toBeVisible();
  await expect(
    partialCreateCrumbs.getByRole("link", {
      name: "Secret Child",
      exact: true,
    }),
  ).toHaveCount(0);
  await screenshot(page, "project-create-nested-partial-1440");
  const partialNestedName = fixtureName("Partial nested repository");
  const partialNestedPath = fixturePath("partial-nested-repository");
  await page.getByLabel(tr("projects.name")).fill(partialNestedName);
  await page.getByLabel(tr("projects.path")).fill(partialNestedPath);
  await page
    .getByRole("button", { name: tr("common.createProject"), exact: true })
    .click();
  await expect(
    page.getByText(
      tr("common.repositoryState", { state: tr("repositoryStates.ready") }),
    ),
  ).toBeVisible();
  await registerResource(
    page,
    "project",
    `${fixture.secret_child_path}/${partialNestedPath}`,
  );
  expect(unauthorizedRequests).toEqual([]);

  await logout(page);
  await login(page, fixture.owner);
  await page.goto(`/projects/new?namespace_id=${fixture.adapters_id}`);
  await expect(page.getByTestId("project-namespace-selector")).toHaveValue(
    String(fixture.adapters_id),
  );
  const createCrumbs = page.getByRole("navigation", {
    name: tr("navigation.breadcrumbs"),
  });
  await expect(
    createCrumbs.getByRole("link", { name: "EPD", exact: true }),
  ).toHaveAttribute("href", `/groups/${fixture.root_path}`);
  await expect(
    createCrumbs.getByRole("link", { name: "Agents", exact: true }),
  ).toHaveAttribute("href", `/groups/${fixture.agents_path}`);
  await expect(
    createCrumbs.getByText("Adapters", { exact: true }),
  ).toBeVisible();
  await expect(
    createCrumbs.getByRole("link", { name: "Adapters", exact: true }),
  ).toHaveCount(0);
  await expect(createCrumbs.getByText("…", { exact: true })).toHaveCount(0);
  await expect(
    createCrumbs.getByRole("link", { name: fixture.agents_path, exact: true }),
  ).toHaveCount(0);
  await screenshot(page, "project-create-nested-fully-authorized-1440");

  await page
    .getByTestId("project-namespace-selector")
    .selectOption(String(fixture.root_id));
  await expect(createCrumbs.getByText("EPD", { exact: true })).toBeVisible();
  await expect(
    createCrumbs.getByRole("link", { name: "EPD", exact: true }),
  ).toHaveCount(0);
  await expect(createCrumbs.getByText("Agents", { exact: true })).toHaveCount(
    0,
  );
  await screenshot(page, "project-create-root-selector-1440");

  await page
    .getByTestId("project-namespace-selector")
    .selectOption(String(fixture.agents_id));
  await expect(
    createCrumbs.getByRole("link", { name: "EPD", exact: true }),
  ).toBeVisible();
  await expect(createCrumbs.getByText("Agents", { exact: true })).toBeVisible();
  await expect(
    createCrumbs.getByRole("link", { name: "Agents", exact: true }),
  ).toHaveCount(0);
  await screenshot(page, "project-create-nested-selector-1440");
  expect(unauthorizedRequests).toEqual([]);
  expect(errors).toEqual([]);
  expect(failed).toEqual([]);
});
