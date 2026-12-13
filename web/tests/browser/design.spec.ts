import { expect, test } from "@playwright/test";
import { mkdir } from "node:fs/promises";

for (const width of [1440, 375]) {
  test(`design foundation at ${width}px`, async ({ page }) => {
    const errors: string[] = [];
    page.on("console", (message) => {
      if (message.type() === "error") errors.push(message.text());
    });
    page.on("pageerror", (error) => errors.push(error.message));
    await page.setViewportSize({ width, height: 1000 });
    await page.goto("/design-preview");
    await expect(
      page.getByRole("heading", { name: "Основа визуальной системы" }),
    ).toBeVisible();
    await page.getByRole("button", { name: "Обычная", exact: true }).click();
    await expect(page.getByText("Проверенных взаимодействий: 1")).toBeVisible();
    await page.getByLabel("Название", { exact: true }).fill("Forteria");
    await expect(page.getByLabel("Название", { exact: true })).toHaveValue(
      "Forteria",
    );
    await expect(
      page.getByRole("button", { name: "Недоступно", exact: true }),
    ).toBeDisabled();
    await expect(
      page.getByRole("button", { name: "Сохранение", exact: true }),
    ).toBeDisabled();
    await page.keyboard.press("Tab");
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth,
    );
    expect(overflow).toBe(false);
    expect(errors).toEqual([]);
    await mkdir("../docs/screenshots", { recursive: true });
    await page.screenshot({
      path: `../docs/screenshots/design-preview-${width}.png`,
      fullPage: true,
    });
  });
}
