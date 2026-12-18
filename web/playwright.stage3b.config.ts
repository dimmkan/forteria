import { defineConfig } from "@playwright/test";
import { existsSync } from "node:fs";

const windowsChrome = "C:/Program Files/Google/Chrome/Application/chrome.exe";
const executablePath =
  process.env.CHROME_PATH ||
  (existsSync(windowsChrome) ? windowsChrome : undefined);
const baseURL = process.env.FORTERIA_BASE_URL;
if (!baseURL) throw new Error("FORTERIA_BASE_URL is required for Stage 3B");

export default defineConfig({
  testDir: "./tests/stage3b",
  fullyParallel: false,
  workers: 1,
  timeout: 120_000,
  reporter: "list",
  globalSetup: [
    "./tests/browser/target-preflight.ts",
    "./tests/stage3b/fixture-setup.ts",
  ],
  globalTeardown: "./tests/stage3b/fixture-teardown.ts",
  use: {
    baseURL,
    headless: true,
    launchOptions: { executablePath },
  },
});
