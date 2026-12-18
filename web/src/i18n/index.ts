import { createI18n } from "vue-i18n";
import { en } from "./locales/en";
import { ru } from "./locales/ru";

export const locales = ["ru", "en"] as const;
export type Locale = (typeof locales)[number];
export const localeStorageKey = "forteria.locale";

export const pluralizationRules = {
  ru(choice: number) {
    if (choice === 0) return 0;
    const value = Math.abs(choice);
    if (value % 10 === 1 && value % 100 !== 11) return 1;
    if (
      value % 10 >= 2 &&
      value % 10 <= 4 &&
      (value % 100 < 10 || value % 100 >= 20)
    )
      return 2;
    return 3;
  },
  en(choice: number) {
    if (choice === 0) return 0;
    return choice === 1 ? 1 : 2;
  },
};

export function isLocale(value: unknown): value is Locale {
  return locales.includes(value as Locale);
}

export function storedLocale(): Locale {
  try {
    const value = window.localStorage.getItem(localeStorageKey);
    if (isLocale(value)) return value;
    const buildLocale = import.meta.env.VITE_FORTERIA_LOCALE;
    return isLocale(buildLocale) ? buildLocale : "ru";
  } catch {
    return "ru";
  }
}

export const i18n = createI18n({
  legacy: false,
  locale: storedLocale(),
  fallbackLocale: false,
  messages: { ru, en },
  missingWarn: true,
  fallbackWarn: false,
  pluralRules: pluralizationRules,
});

export function currentLocale(): Locale {
  return i18n.global.locale.value as Locale;
}

export function setLocale(locale: Locale): void {
  if (!isLocale(locale)) return;
  i18n.global.locale.value = locale;
  try {
    window.localStorage.setItem(localeStorageKey, locale);
  } catch {
    return;
  } finally {
    document.documentElement.lang = locale;
  }
}

export function initializeLocale(): void {
  document.documentElement.lang = currentLocale();
}
