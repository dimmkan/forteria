import { expect, type Page } from "@playwright/test";
import { en } from "../src/i18n/locales/en";
import { ru } from "../src/i18n/locales/ru";

export const locale: "ru" | "en" =
  process.env.FORTERIA_LOCALE === "en" ? "en" : "ru";

export function trFor(
  selected: "ru" | "en",
  key: string,
  values: Record<string, string | number> = {},
) {
  const value = key
    .split(".")
    .reduce<unknown>(
      (current, part) =>
        current && typeof current === "object"
          ? (current as Record<string, unknown>)[part]
          : undefined,
      selected === "en" ? en : ru,
    );
  if (typeof value !== "string")
    throw new Error(`Missing test translation ${locale}:${key}`);
  return Object.entries(values).reduce(
    (message, [name, replacement]) =>
      message.replaceAll(`{${name}}`, String(replacement)),
    value,
  );
}

export function tr(key: string, values: Record<string, string | number> = {}) {
  return trFor(locale, key, values);
}

export async function installLocale(page: Page, value = locale) {
  await page.addInitScript(
    ({ key, locale: stored }) => {
      if (!window.localStorage.getItem(key)) {
        window.localStorage.setItem(key, stored);
      }
    },
    { key: "forteria.locale", locale: value },
  );
}

export async function expectNoRawKeys(page: Page, expectedLocale = locale) {
  const keys = await page.locator("body").evaluate((body) => {
    const text = (body as HTMLElement).innerText;
    return (
      text.match(
        /\b(?:app|auth|common|errors|groups|home|language|members|navigation|preview|projects|repository|settings|visibility)\.[a-zA-Z][\w.]+/g,
      ) ?? []
    );
  });
  expect(keys).toEqual([]);
  await expect(page.locator("html")).toHaveAttribute("lang", expectedLocale);
}
