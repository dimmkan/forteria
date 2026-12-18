import { expect, test, type Page } from "@playwright/test";
import { mkdir } from "node:fs/promises";
import { installLocale, locale, tr } from "../locale";

async function expectBrandAssets(page: Page) {
  const manifestResponse = await page.request.get("/manifest.webmanifest");
  expect(manifestResponse.status()).toBe(200);
  expect(manifestResponse.headers()["content-type"]).toContain(
    "application/manifest+json",
  );
  const manifest = await manifestResponse.json();
  expect(manifest.name).toBe("Forteria");
  expect(manifest.short_name).toBe("Forteria");
  expect(manifest.theme_color).toBe("#040c18");
  expect(manifest.icons.map((icon: { src: string }) => icon.src)).toEqual([
    "/icon-192.png",
    "/icon-512.png",
    "/icon-maskable-512.png",
  ]);
  for (const [url, size] of [
    ["/favicon-16.png", 16],
    ["/favicon-32.png", 32],
    ["/favicon-48.png", 48],
    ["/apple-touch-icon.png", 180],
    ["/icon-192.png", 192],
    ["/icon-512.png", 512],
    ["/icon-maskable-512.png", 512],
  ] as const) {
    const response = await page.request.get(url);
    expect(response.status()).toBe(200);
    expect(response.headers()["content-type"]).toContain("image/png");
    const body = await response.body();
    expect(body.subarray(1, 4).toString()).toBe("PNG");
    expect(body.readUInt32BE(16)).toBe(size);
    expect(body.readUInt32BE(20)).toBe(size);
  }
  const ico = await page.request.get("/favicon.ico");
  expect(ico.status()).toBe(200);
  expect(ico.headers()["content-type"]).toMatch(
    /image\/(x-icon|vnd.microsoft.icon)/,
  );
  const icoBody = await ico.body();
  expect(icoBody.readUInt16LE(4)).toBe(3);
  expect(icoBody[6]).toBe(16);
  expect(icoBody[22]).toBe(32);
  expect(icoBody[38]).toBe(48);
  const svg = await page.request.get("/favicon.svg");
  expect(svg.status()).toBe(200);
  expect(svg.headers()["content-type"]).toContain("image/svg+xml");
}

for (const width of [1440, 375]) {
  test(`design foundation at ${width}px (${locale})`, async ({ page }) => {
    await installLocale(page);
    test.skip(
      Boolean(process.env.FORTERIA_BASE_URL),
      "development-only preview",
    );
    const errors: string[] = [];
    const failedResponses: string[] = [];
    page.on("console", (message) => {
      const expectedUnauthorized = message
        .text()
        .includes("401 (Unauthorized)");
      if (message.type() === "error" && !expectedUnauthorized)
        errors.push(message.text());
    });
    page.on("pageerror", (error) => errors.push(error.message));
    page.on("response", (response) => {
      const expectedUnauthorized =
        response.url().endsWith("/api/v4/user") && response.status() === 401;
      if (response.status() >= 400 && !expectedUnauthorized)
        failedResponses.push(`${response.status()} ${response.url()}`);
    });
    await page.setViewportSize({ width, height: 1000 });
    await page.goto("/design-preview");
    await expect(
      page.getByRole("heading", { name: tr("preview.title") }),
    ).toBeVisible();
    const lockup = page.getByRole("img", { name: "Forteria", exact: true });
    await expect(lockup).toBeVisible();
    expect(
      await lockup.evaluate((image: HTMLImageElement) => image.naturalWidth),
    ).toBeGreaterThan(0);
    await page
      .getByRole("button", { name: tr("preview.default"), exact: true })
      .click();
    await expect(
      page.getByText(tr("preview.interactions", { count: 1 })),
    ).toBeVisible();
    await page.getByLabel(tr("common.name"), { exact: true }).fill("Forteria");
    await expect(
      page.getByLabel(tr("common.name"), { exact: true }),
    ).toHaveValue("Forteria");
    await expect(
      page.getByRole("button", { name: tr("preview.disabled"), exact: true }),
    ).toBeDisabled();
    await expect(
      page.getByRole("button", { name: tr("preview.saving"), exact: true }),
    ).toBeDisabled();
    await page.keyboard.press("Tab");
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth,
      ),
    ).toBe(false);
    await expectBrandAssets(page);
    expect(errors).toEqual([]);
    expect(failedResponses).toEqual([]);
    await mkdir("../.cache/stage2-browser", { recursive: true });
    await page.screenshot({
      path: `../.cache/stage2-browser/design-preview-${width}-${locale}.png`,
      fullPage: true,
    });
  });

  test(`home brand and assets at ${width}px (${locale})`, async ({ page }) => {
    await installLocale(page);
    const errors: string[] = [];
    const failedResponses: string[] = [];
    page.on("console", (message) => {
      const expectedUnauthorized = message
        .text()
        .includes("401 (Unauthorized)");
      if (message.type() === "error" && !expectedUnauthorized)
        errors.push(message.text());
    });
    page.on("pageerror", (error) => errors.push(error.message));
    page.on("response", (response) => {
      const expectedUnauthorized =
        response.url().endsWith("/api/v4/user") && response.status() === 401;
      if (response.status() >= 400 && !expectedUnauthorized)
        failedResponses.push(`${response.status()} ${response.url()}`);
    });
    await page.setViewportSize({ width, height: 1000 });
    await page.goto("/");
    await expect(page.getByRole("heading", { name: "Forteria" })).toBeVisible();
    const logo = page.locator('img[src="/logo.svg"]');
    await expect(logo).toBeVisible();
    expect(
      await logo.evaluate((image: HTMLImageElement) => image.naturalWidth),
    ).toBeGreaterThan(0);
    const lockup = page.getByRole("img", { name: "Forteria", exact: true });
    await expect(lockup).toBeVisible();
    expect(
      await lockup.evaluate((image: HTMLImageElement) => image.naturalWidth),
    ).toBeGreaterThan(0);
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth,
      ),
    ).toBe(false);
    await expectBrandAssets(page);
    expect(errors).toEqual([]);
    expect(failedResponses).toEqual([]);
    await mkdir("../.cache/stage2-browser", { recursive: true });
    await page.screenshot({
      path: `../.cache/stage2-browser/home-${width}-${locale}.png`,
      fullPage: true,
    });
  });
}
