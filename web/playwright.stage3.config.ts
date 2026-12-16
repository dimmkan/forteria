import { defineConfig } from "@playwright/test";
import { existsSync } from "node:fs";

const windowsChrome = "C:/Program Files/Google/Chrome/Application/chrome.exe";
const executablePath =
  process.env.CHROME_PATH ||
  (existsSync(windowsChrome) ? windowsChrome : undefined);

if (!process.env.FORTERIA_BASE_URL || !process.env.FORTERIA_STAGE3_FIXTURE) {
  throw new Error("FORTERIA_BASE_URL and FORTERIA_STAGE3_FIXTURE are required");
}

export default defineConfig({
  testDir: "./tests/stage3",
  fullyParallel: false,
  workers: 1,
  reporter: "list",
  use: {
    baseURL: process.env.FORTERIA_BASE_URL,
    headless: true,
    launchOptions: { executablePath },
  },
});
