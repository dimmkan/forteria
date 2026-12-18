import { expect, test, type Page } from "@playwright/test";
import { mkdir } from "node:fs/promises";
import { installLocale, locale, tr } from "../locale";

function watch(page: Page) {
  const errors: string[] = [];
  const failed: string[] = [];
  page.on("console", (message) => {
    const expectedUnauthorized = message.text().includes("401 (Unauthorized)");
    if (message.type() === "error" && !expectedUnauthorized)
      errors.push(message.text());
  });
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("response", (response) => {
    const expectedUnauthorized =
      response.url().endsWith("/api/v4/user") && response.status() === 401;
    if (response.status() >= 400 && !expectedUnauthorized) {
      failed.push(`${response.status()} ${response.url()}`);
    }
  });
  return { errors, failed };
}

async function registerAPI(page: Page, username: string) {
  const csrf = await page.request.get("/auth/csrf");
  expect(csrf.status()).toBe(200);
  expect(csrf.headers()["cache-control"]).toBe("no-store");
  const { csrf_token } = await csrf.json();
  const response = await page.request.post("/auth/register", {
    headers: { "X-CSRF-Token": csrf_token },
    data: {
      username,
      email: `${username}@example.invalid`,
      name: username,
      password: "browser-fixture-password",
    },
  });
  expect(response.status()).toBe(201);
  await page.context().clearCookies();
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

async function followSidebarLink(page: Page, width: number, name: string) {
  if (width < 768) {
    await page
      .getByRole("button", { name: tr("navigation.openContext") })
      .click();
  }
  await page.getByRole("link", { name, exact: true }).click();
}

for (const width of [1440, 375]) {
  test(`registration, groups, members and logout at ${width}px (${locale})`, async ({
    page,
  }) => {
    await installLocale(page);
    const { errors, failed } = watch(page);
    const suffix = `${Date.now()}${width}`;
    const owner = `ui${suffix}`;
    const peer = `peer${suffix}`;
    const groupPath = `ui-group-${suffix}`;
    await page.setViewportSize({ width, height: 1000 });
    await registerAPI(page, peer);
    await page.goto("/register");
    await page.getByLabel(tr("auth.displayName")).fill("UI Owner");
    await page.getByLabel("Username", { exact: true }).fill(owner);
    await page
      .getByLabel("Email", { exact: true })
      .fill(`${owner}@example.invalid`);
    await page
      .getByLabel(tr("auth.password"), { exact: true })
      .fill("browser-fixture-password");
    await page.getByRole("button", { name: tr("auth.registerAction") }).click();
    await expect(
      page.getByRole("heading", {
        name: tr("auth.welcome", { name: "UI Owner" }),
      }),
    ).toBeVisible();
    await logout(page);
    await page.getByLabel(tr("auth.loginOrEmail")).fill(owner);
    await page
      .getByLabel(tr("auth.password"), { exact: true })
      .fill("browser-fixture-password");
    await page
      .getByRole("button", { name: tr("auth.login"), exact: true })
      .click();
    await expect(
      page.getByRole("heading", {
        name: tr("auth.welcome", { name: "UI Owner" }),
      }),
    ).toBeVisible();
    const csrfRestored = page.waitForResponse(
      (response) =>
        response.url().endsWith("/auth/csrf") && response.status() === 200,
    );
    await page.reload();
    await csrfRestored;
    await expect(page.getByText(`@${owner}`)).toBeAttached();
    await page.goto("/groups/new");
    await page.getByLabel(tr("common.name"), { exact: true }).fill("UI Group");
    await page.getByLabel("Path", { exact: true }).fill(groupPath);
    await page
      .getByRole("button", { name: tr("common.createGroup"), exact: true })
      .click();
    await expect(
      page.getByRole("heading", { name: "UI Group", exact: true }),
    ).toBeVisible();
    await followSidebarLink(page, width, tr("common.members"));
    await page.getByLabel(tr("members.existingUsername")).fill(peer);
    await page
      .getByLabel(tr("members.role"), { exact: true })
      .selectOption("20");
    await page
      .getByRole("button", { name: tr("members.add"), exact: true })
      .click();
    await expect(page.getByText(`@${peer}`)).toBeVisible();
    await mkdir("../.cache/stage2-browser", { recursive: true });
    await page.screenshot({
      path: `../.cache/stage2-browser/members-${width}-${locale}.png`,
      fullPage: true,
    });
    await followSidebarLink(page, width, tr("common.settings"));
    await page.getByLabel("Path", { exact: true }).fill(`${groupPath}-renamed`);
    await page.getByRole("button", { name: tr("common.save") }).click();
    await expect(page.getByText(tr("common.saved"))).toBeVisible();
    await expect(
      page.getByText(`${groupPath}-renamed`, { exact: false }).first(),
    ).toBeVisible();
    await page.screenshot({
      path: `../.cache/stage2-browser/settings-${width}-${locale}.png`,
      fullPage: true,
    });
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth,
      ),
    ).toBe(false);
    await logout(page);
    await page.reload();
    await expect(
      page.getByRole("heading", { name: tr("auth.loginTitle") }),
    ).toBeVisible();
    expect(
      await page.evaluate(() => document.body.innerText.includes("GitLab")),
    ).toBe(false);
    expect(errors).toEqual([]);
    expect(failed).toEqual([]);
  });
}
