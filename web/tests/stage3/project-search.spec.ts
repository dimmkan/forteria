import { expect, test, type Page, type Route } from "@playwright/test";
import { installLocale, locale, tr } from "../locale";

function deferred() {
  let resolve!: () => void;
  const promise = new Promise<void>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

function project(id: number, name: string, path: string) {
  return {
    id,
    namespace_id: 1,
    namespace_path: "stage3",
    namespace_name: "Stage 3",
    namespace_kind: "group",
    namespace_visibility: "public",
    root_namespace_id: 1,
    path,
    path_with_namespace: `stage3/${path}`,
    name,
    description: "",
    visibility: "public",
    web_url: `/stage3/${path}`,
    http_url_to_repo: `/stage3/${path}.git`,
    relative_path: `@forteria/${id}.git`,
    repository_state: "ready",
    created_at: "2026-12-17T00:00:00Z",
    updated_at: "2026-12-17T00:00:00Z",
  };
}

async function fulfill(
  route: Route,
  items: unknown[],
  total: number,
  totalPages: number,
  status = 200,
) {
  await route.fulfill({
    status,
    contentType: "application/json",
    headers: {
      "X-Total": String(total),
      "X-Total-Pages": String(totalPages),
    },
    body: JSON.stringify(
      status === 200 ? items : { message: "current failure" },
    ),
  });
}

async function afterResponse(page: Page) {
  await page.evaluate(
    () =>
      new Promise<void>((resolve) => {
        requestAnimationFrame(() => requestAnimationFrame(() => resolve()));
      }),
  );
}

async function search(page: Page, value: string) {
  await page.getByLabel(tr("projects.searchLabel")).fill(value);
  await page
    .getByRole("button", { name: tr("common.search"), exact: true })
    .click();
}

for (const width of [1440, 375]) {
  test(`project search request sequencing keeps filtered results and pagination at ${width}px (${locale})`, async ({
    page,
  }) => {
    await installLocale(page);
    await page.setViewportSize({ width, height: 1000 });
    const initial = deferred();
    const initialSeen = deferred();
    const initialResponse = page.waitForResponse((response) => {
      const url = new URL(response.url());
      return (
        url.pathname === "/api/v4/projects" && !url.searchParams.has("search")
      );
    });
    await page.route("**/api/v4/projects?*", async (route) => {
      const url = new URL(route.request().url());
      if (!url.searchParams.has("search")) {
        initialSeen.resolve();
        await initial.promise;
        await fulfill(route, [project(1, "Stale unfiltered", "stale")], 99, 10);
        return;
      }
      expect(url.searchParams.get("search")).toBe("Maintainer update");
      const requestedPage = Number(url.searchParams.get("page"));
      await fulfill(route, [project(2, "Repo maintained", "repo")], 21, 3);
      expect(requestedPage).toBeGreaterThanOrEqual(1);
    });

    await page.goto("/projects");
    await initialSeen.promise;
    await search(page, "Maintainer update");
    await expect(
      page.getByText("Repo maintained", { exact: true }),
    ).toBeVisible();
    await expect(page.locator(".f-skeleton")).toHaveCount(0);
    await expect(page.locator(".pagination")).toContainText(
      tr("common.pageOfTotal", { page: 1, pages: 3, total: 21 }),
    );

    initial.resolve();
    await (await initialResponse).finished();
    await afterResponse(page);
    await expect(page.locator(".project-list-row")).toHaveCount(1);
    await expect(
      page.getByText("Repo maintained", { exact: true }),
    ).toBeVisible();
    await expect(
      page.getByText("Stale unfiltered", { exact: true }),
    ).toHaveCount(0);
    await expect(page.locator(".pagination")).toContainText(
      tr("common.pageOfTotal", { page: 1, pages: 3, total: 21 }),
    );
    await expect(page.locator(".f-skeleton")).toHaveCount(0);

    await page
      .getByRole("button", { name: tr("common.next"), exact: true })
      .click();
    await expect(page.locator(".pagination")).toContainText(
      tr("common.pageOfTotal", { page: 2, pages: 3, total: 21 }),
    );
    await expect(page.getByLabel(tr("projects.searchLabel"))).toHaveValue(
      "Maintainer update",
    );
    await expect(page.locator(".project-list-row")).toHaveCount(1);
  });

  test(`project search ignores stale errors, successes and rapid queries at ${width}px (${locale})`, async ({
    browser,
  }) => {
    const context = await browser.newContext({
      viewport: { width, height: 1000 },
    });
    await context.addInitScript(
      ({ key, value }) => window.localStorage.setItem(key, value),
      { key: "forteria.locale", value: locale },
    );
    const page = await context.newPage();
    const errors: string[] = [];
    page.on("pageerror", (error) => errors.push(error.message));

    const oldError = deferred();
    const oldErrorSeen = deferred();
    await page.route("**/api/v4/projects?*", async (route) => {
      const url = new URL(route.request().url());
      if (!url.searchParams.has("search")) {
        oldErrorSeen.resolve();
        await oldError.promise;
        await fulfill(route, [], 0, 1, 500);
        return;
      }
      await fulfill(route, [project(2, "Repo maintained", "repo")], 21, 3);
    });
    await page.goto("/projects");
    await oldErrorSeen.promise;
    await search(page, "Maintainer update");
    await expect(
      page.getByText("Repo maintained", { exact: true }),
    ).toBeVisible();
    const staleErrorResponse = page.waitForResponse(
      (response) =>
        new URL(response.url()).pathname === "/api/v4/projects" &&
        !new URL(response.url()).searchParams.has("search"),
    );
    oldError.resolve();
    await (await staleErrorResponse).finished();
    await afterResponse(page);
    await expect(page.getByRole("alert")).toHaveCount(0);
    await expect(
      page.getByText("Repo maintained", { exact: true }),
    ).toBeVisible();
    await expect(page.locator(".f-skeleton")).toHaveCount(0);
    await page.close();

    const secondPage = await context.newPage();
    secondPage.on("pageerror", (error) => errors.push(error.message));
    const oldSuccess = deferred();
    const oldSuccessSeen = deferred();
    const currentError = deferred();
    const currentErrorSeen = deferred();
    await secondPage.route("**/api/v4/projects?*", async (route) => {
      const url = new URL(route.request().url());
      if (!url.searchParams.has("search")) {
        oldSuccessSeen.resolve();
        await oldSuccess.promise;
        await fulfill(route, [project(1, "Stale success", "stale")], 99, 10);
        return;
      }
      currentErrorSeen.resolve();
      await currentError.promise;
      await fulfill(route, [], 0, 1, 500);
    });
    await secondPage.goto("/projects");
    await oldSuccessSeen.promise;
    await search(secondPage, "current");
    await currentErrorSeen.promise;
    const staleSuccessResponse = secondPage.waitForResponse(
      (response) =>
        new URL(response.url()).pathname === "/api/v4/projects" &&
        !new URL(response.url()).searchParams.has("search"),
    );
    currentError.resolve();
    await expect(secondPage.getByRole("alert")).toContainText(
      tr("errors.server"),
    );
    oldSuccess.resolve();
    await (await staleSuccessResponse).finished();
    await afterResponse(secondPage);
    await expect(secondPage.getByRole("alert")).toContainText(
      tr("errors.server"),
    );
    await expect(
      secondPage.getByText("Stale success", { exact: true }),
    ).toHaveCount(0);
    await expect(secondPage.locator(".project-list-row")).toHaveCount(0);
    await expect(secondPage.locator(".f-skeleton")).toHaveCount(0);
    await secondPage.close();

    const thirdPage = await context.newPage();
    thirdPage.on("pageerror", (error) => errors.push(error.message));
    const firstSearch = deferred();
    const firstSearchSeen = deferred();
    await thirdPage.route("**/api/v4/projects?*", async (route) => {
      const url = new URL(route.request().url());
      const query = url.searchParams.get("search");
      if (!query) {
        await fulfill(route, [project(1, "Initial project", "initial")], 1, 1);
        return;
      }
      if (query === "first") {
        firstSearchSeen.resolve();
        await firstSearch.promise;
        await fulfill(route, [project(3, "First stale", "first")], 50, 5);
        return;
      }
      expect(query).toBe("Maintainer update");
      await fulfill(route, [project(2, "Repo maintained", "repo")], 21, 3);
    });
    await thirdPage.goto("/projects");
    await expect(
      thirdPage.getByText("Initial project", { exact: true }),
    ).toBeVisible();
    await search(thirdPage, "first");
    await firstSearchSeen.promise;
    await search(thirdPage, "Maintainer update");
    await expect(
      thirdPage.getByText("Repo maintained", { exact: true }),
    ).toBeVisible();
    await expect(thirdPage.locator(".f-skeleton")).toHaveCount(0);
    const firstSearchResponse = thirdPage.waitForResponse((response) => {
      const url = new URL(response.url());
      return (
        url.pathname === "/api/v4/projects" &&
        url.searchParams.get("search") === "first"
      );
    });
    firstSearch.resolve();
    await (await firstSearchResponse).finished();
    await afterResponse(thirdPage);
    await expect(thirdPage.getByLabel(tr("projects.searchLabel"))).toHaveValue(
      "Maintainer update",
    );
    await expect(thirdPage).toHaveURL(/search=Maintainer\+update/);
    await expect(thirdPage.locator(".project-list-row")).toHaveCount(1);
    await expect(
      thirdPage.getByText("Repo maintained", { exact: true }),
    ).toBeVisible();
    await expect(
      thirdPage.getByText("First stale", { exact: true }),
    ).toHaveCount(0);
    await expect(thirdPage.locator(".pagination")).toContainText(
      tr("common.pageOfTotal", { page: 1, pages: 3, total: 21 }),
    );
    await expect(thirdPage.locator(".f-skeleton")).toHaveCount(0);

    const abandoned = deferred();
    const abandonedSeen = deferred();
    await thirdPage.unroute("**/api/v4/projects?*");
    await thirdPage.route("**/api/v4/projects?*", async (route) => {
      abandonedSeen.resolve();
      await abandoned.promise;
      await fulfill(route, [project(4, "Abandoned", "abandoned")], 1, 1);
    });
    await thirdPage.goto("/projects");
    await abandonedSeen.promise;
    await thirdPage.goto("/login");
    abandoned.resolve();
    await afterResponse(thirdPage);
    await expect(
      thirdPage.getByRole("heading", { name: tr("auth.loginTitle") }),
    ).toBeVisible();
    expect(errors).toEqual([]);
    await context.close();
  });
}
