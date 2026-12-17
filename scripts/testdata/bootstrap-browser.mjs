import { readFile, mkdir, writeFile } from "node:fs/promises";
import { createRequire } from "node:module";
import { existsSync } from "node:fs";

const require = createRequire(
  new URL("../../web/package.json", import.meta.url),
);
const { chromium } = require("playwright");
const [baseURL, credentialsPath, screenshotDir] = process.argv.slice(2);
if (!baseURL || !credentialsPath || !screenshotDir) {
  throw new Error(
    "base URL, credentials file and screenshot directory are required",
  );
}
const credentials = JSON.parse(await readFile(credentialsPath, "utf8"));
const windowsChrome = "C:/Program Files/Google/Chrome/Application/chrome.exe";
const executablePath =
  process.env.CHROME_PATH ||
  (existsSync(windowsChrome) ? windowsChrome : undefined);
const browser = await chromium.launch({ headless: true, executablePath });
const page = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
const errors = [];
const unexpected = [];
page.on("pageerror", (error) => errors.push(error.message));
page.on("console", (message) => {
  if (
    message.type() === "error" &&
    !message.text().includes("401 (Unauthorized)")
  ) {
    errors.push(message.text());
  }
});
page.on("response", (response) => {
  const expectedUnauthorized =
    response.url().endsWith("/api/v4/user") && response.status() === 401;
  if (response.status() >= 400 && !expectedUnauthorized) {
    unexpected.push(`${response.status()} ${response.url()}`);
  }
});
try {
  await page.goto(`${baseURL}/login`);
  await page.getByLabel("Username или email").fill(credentials.username);
  await page.getByLabel("Пароль", { exact: true }).fill(credentials.password);
  const loginResponse = page.waitForResponse(
    (response) =>
      response.url().endsWith("/auth/login") && response.status() === 200,
  );
  await page.getByRole("button", { name: "Войти", exact: true }).click();
  await loginResponse;
  await page
    .getByRole("heading", { name: "Добро пожаловать, bootstrap" })
    .waitFor();
  await mkdir(screenshotDir, { recursive: true });
  await page.screenshot({
    path: `${screenshotDir}/authenticated-1440.png`,
    fullPage: true,
  });
  const userMenuTrigger = page.getByRole("button", {
    name: "Меню пользователя",
    exact: true,
  });
  await userMenuTrigger.waitFor({ state: "visible" });
  await userMenuTrigger.click();
  await page
    .getByRole("region", { name: "Действия пользователя", exact: true })
    .waitFor({ state: "visible" });
  const logoutResponse = page.waitForResponse(
    (response) =>
      response.url().endsWith("/auth/logout") && response.status() === 204,
  );
  await page.getByRole("button", { name: "Выйти", exact: true }).click();
  await logoutResponse;
  await page.getByRole("heading", { name: "Вход в Forteria" }).waitFor();
  await page.reload();
  await page.getByRole("heading", { name: "Вход в Forteria" }).waitFor();
  await page.screenshot({
    path: `${screenshotDir}/logout-1440.png`,
    fullPage: true,
  });
  await page.goto(`${baseURL}/groups`);
  await page.waitForURL(
    (url) =>
      url.pathname === "/login" && url.searchParams.get("next") === "/groups",
  );
  await page.getByRole("heading", { name: "Вход в Forteria" }).waitFor();
  const protectedResponse = await page.request.get(`${baseURL}/api/v4/user`);
  if (protectedResponse.status() !== 401) {
    throw new Error(
      `protected user endpoint returned ${protectedResponse.status()}`,
    );
  }
  await page.screenshot({
    path: `${screenshotDir}/protected-route-denied-1440.png`,
    fullPage: true,
  });
  if (errors.length || unexpected.length) {
    throw new Error(
      `browser errors=${errors.length} unexpected_responses=${unexpected.length}`,
    );
  }
  await writeFile(
    `${screenshotDir}/browser-result.json`,
    JSON.stringify({
      login: 200,
      authenticated_ui: true,
      user_menu_opened: true,
      logout: 204,
      login_page: true,
      protected_route_redirect: "/login?next=/groups",
      protected_user_api: 401,
      console_errors: 0,
      unexpected_responses: 0,
    }),
  );
} finally {
  await browser.close();
}
