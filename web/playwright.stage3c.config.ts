import { defineConfig } from "@playwright/test";
import { existsSync } from "node:fs";

const windowsChrome = "C:/Program Files/Google/Chrome/Application/chrome.exe";
const executablePath =
  process.env.CHROME_PATH ||
  (existsSync(windowsChrome) ? windowsChrome : undefined);
const baseURL = process.env.FORTERIA_BASE_URL;
if (!baseURL || !process.env.FORTERIA_STAGE3C_FIXTURE) {
  throw new Error(
    "FORTERIA_BASE_URL and FORTERIA_STAGE3C_FIXTURE are required",
  );
}

export default defineConfig({
  testDir: "./tests/stage3c",
  fullyParallel: false,
  workers: 1,
  timeout: 120_000,
  reporter: "list",
  globalSetup: "./tests/browser/target-preflight.ts",
  use: {
    baseURL,
    headless: true,
    launchOptions: { executablePath },
  },
});
