import { defineConfig } from "@playwright/test";
import { existsSync } from "node:fs";

const windowsChrome = "C:/Program Files/Google/Chrome/Application/chrome.exe";
const executablePath =
  process.env.CHROME_PATH ||
  (existsSync(windowsChrome) ? windowsChrome : undefined);
const baseURL = process.env.FORTERIA_BASE_URL || "http://127.0.0.1:5173";

export default defineConfig({
  testDir: "./tests/browser",
  fullyParallel: false,
  workers: 1,
  reporter: "list",
  globalSetup: "./tests/browser/target-preflight.ts",
  use: {
    baseURL,
    headless: true,
    launchOptions: { executablePath },
  },
  webServer: process.env.FORTERIA_BASE_URL
    ? undefined
    : {
        command: "npm run dev -- --host 127.0.0.1",
        url: "http://127.0.0.1:5173/design-preview",
        reuseExistingServer: !process.env.CI,
      },
});
