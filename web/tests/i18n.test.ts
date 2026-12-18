import { readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import {
  baseParse,
  NodeTypes,
  type ElementNode,
  type RootNode,
  type SimpleExpressionNode,
  type TemplateChildNode,
} from "@vue/compiler-dom";
import { parse as parseSfc } from "@vue/compiler-sfc";
import { createI18n } from "vue-i18n";
import { beforeEach, describe, expect, it } from "vitest";
import { en } from "../src/i18n/locales/en";
import { ru } from "../src/i18n/locales/ru";
import {
  localeStorageKey,
  pluralizationRules,
  setLocale,
  storedLocale,
} from "../src/i18n";

type Catalog = Record<string, unknown>;

function flatten(catalog: Catalog, prefix = ""): Record<string, string> {
  const result: Record<string, string> = {};
  for (const [key, value] of Object.entries(catalog)) {
    const path = prefix ? `${prefix}.${key}` : key;
    if (value && typeof value === "object") {
      Object.assign(result, flatten(value as Catalog, path));
    } else {
      result[path] = String(value);
    }
  }
  return result;
}

const russian = flatten(ru);
const english = flatten(en);

function placeholders(message: string) {
  return [
    ...new Set(
      [...message.matchAll(/\{([A-Za-z0-9_]+)\}/g)].map((match) => match[1]),
    ),
  ].sort();
}

function sourceFiles(directory: string): string[] {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = `${directory}/${entry.name}`;
    return entry.isDirectory()
      ? sourceFiles(path)
      : /\.(?:vue|ts)$/.test(path)
        ? [path]
        : [];
  });
}

describe("centralized locale catalogs", () => {
  it("has identical recursive RU/EN keys without duplicate object keys", () => {
    expect(Object.keys(english).sort()).toEqual(Object.keys(russian).sort());
    expect(Object.keys(russian).length).toBeGreaterThan(250);
  });

  it("uses the same placeholders and valid plural variants", () => {
    for (const [key, message] of Object.entries(russian)) {
      expect(placeholders(english[key]), key).toEqual(placeholders(message));
      if (message.includes("|")) {
        expect(
          message.split("|").map((part) => part.trim()),
          key,
        ).toHaveLength(4);
        expect(
          english[key].split("|").map((part) => part.trim()),
          key,
        ).toHaveLength(3);
      }
    }
  });

  it("renders correct Russian and English plural forms for real counters", () => {
    const i18n = createI18n({
      legacy: false,
      locale: "ru",
      messages: { ru, en },
      pluralRules: pluralizationRules,
    });
    const expected = {
      ru: ["нет проектов", "1 проект", "2 проекта", "5 проектов", "21 проект"],
      en: [
        "no projects",
        "1 project",
        "2 projects",
        "5 projects",
        "21 projects",
      ],
    } as const;
    expect(i18n.global.pluralRules.ru(5, 4)).toBe(3);
    for (const locale of ["ru", "en"] as const) {
      i18n.global.locale.value = locale;
      const rendered = [0, 1, 2, 5, 21].map((count) =>
        i18n.global.t("groups.projectCount", { count }, count),
      );
      expect(rendered).toEqual(expected[locale]);
      expect(
        [0, 1, 2, 5, 21].map((count) =>
          i18n.global.t("repository.commitCount", { count }, count),
        ),
      ).toEqual(
        locale === "ru"
          ? ["нет коммитов", "1 коммит", "2 коммита", "5 коммитов", "21 коммит"]
          : ["no commits", "1 commit", "2 commits", "5 commits", "21 commits"],
      );
    }
  });

  it("renders localized form placeholders in both locales", () => {
    const i18n = createI18n({
      legacy: false,
      locale: "ru",
      messages: { ru, en },
    });
    for (const locale of ["ru", "en"] as const) {
      i18n.global.locale.value = locale;
      expect({
        groupName: i18n.global.t("groups.namePlaceholder"),
        groupPath: i18n.global.t("groups.pathPlaceholder"),
        projectName: i18n.global.t("projects.namePlaceholder"),
        projectPath: i18n.global.t("projects.pathPlaceholder"),
        username: i18n.global.t("auth.usernamePlaceholder"),
        email: i18n.global.t("auth.emailPlaceholder"),
        member: i18n.global.t("members.usernamePlaceholder"),
      }).toEqual({
        groupName: locale === "ru" ? "Платформа" : "Platform",
        groupPath: "platform",
        projectName: locale === "ru" ? "Демо" : "Demo",
        projectPath: "demo",
        username: "ivan",
        email: "ivan@example.com",
        member: locale === "ru" ? "ivan" : "username",
      });
    }
  });

  it("references every catalog key from application code", () => {
    const source = sourceFiles(resolve("src"))
      .filter((path) => !path.includes("/i18n/locales/"))
      .map((path) => readFileSync(path, "utf8"))
      .join("\n");
    const unused = Object.keys(russian).filter(
      (key) =>
        !source.includes(`"${key}"`) &&
        !source.includes(`'${key}'`) &&
        !key.startsWith("repositoryStates."),
    );
    expect(unused).toEqual([]);
  });

  it("rejects hardcoded user-facing template strings", () => {
    const failures: string[] = [];
    for (const path of sourceFiles(resolve("src")).filter((path) =>
      path.endsWith(".vue"),
    )) {
      const source = readFileSync(path, "utf8");
      const descriptor = parseSfc(source).descriptor;
      const template = descriptor.template?.content;
      if (!template) continue;
      const visit = (
        node:
          | RootNode
          | TemplateChildNode
          | SimpleExpressionNode
          | (string | symbol),
        technical = false,
      ): void => {
        if (typeof node === "string" || typeof node === "symbol") return;
        if (node.type === NodeTypes.ELEMENT) {
          const element = node as ElementNode;
          for (const property of element.props) {
            if (
              property.type === NodeTypes.ATTRIBUTE &&
              ["label", "aria-label", "title", "alt", "placeholder"].includes(
                property.name,
              ) &&
              property.value?.content &&
              !(
                property.name !== "placeholder" &&
                ["Forteria", "Username", "Email"].includes(
                  property.value.content,
                )
              )
            ) {
              failures.push(
                `${path}: ${property.name}="${property.value.content}"`,
              );
            }
            if (
              property.type === NodeTypes.DIRECTIVE &&
              property.name === "bind" &&
              property.arg?.type === NodeTypes.SIMPLE_EXPRESSION &&
              property.arg.content === "placeholder" &&
              property.exp?.type === NodeTypes.SIMPLE_EXPRESSION
            ) {
              const literal = property.exp.content
                .trim()
                .match(/^(['"])(.*)\1$/);
              if (literal) {
                failures.push(`${path}: :placeholder="${literal[2]}"`);
              }
            }
          }
        }
        if (node.type === NodeTypes.TEXT && !technical) {
          const text = node.content.trim();
          if (/[A-Za-zА-Яа-яЁё]/.test(text) && text !== "Forteria") {
            failures.push(`${path}: text "${text}"`);
          }
        }
        if ("children" in node) {
          const childTechnical =
            technical ||
            (node.type === NodeTypes.ELEMENT &&
              ["pre", "code"].includes(node.tag));
          for (const child of node.children) visit(child, childTechnical);
        }
      };
      visit(baseParse(template));
    }
    for (const path of sourceFiles(resolve("src"))) {
      const source = readFileSync(path, "utf8");
      const scripts = path.endsWith(".vue")
        ? [
            parseSfc(source).descriptor.script?.content,
            parseSfc(source).descriptor.scriptSetup?.content,
          ]
        : [source];
      for (const script of scripts.filter((value) => value !== undefined)) {
        const patterns = [
          /\bplaceholder\s*:\s*(['"])([^'"]+)\1/g,
          /\.placeholder\s*=\s*(['"])([^'"]+)\1/g,
          /\.setAttribute\(\s*(['"])placeholder\1\s*,\s*(['"])([^'"]+)\2/g,
        ];
        for (const pattern of patterns) {
          for (const match of script.matchAll(pattern)) {
            failures.push(`${path}: JS placeholder="${match.at(-1)}"`);
          }
        }
      }
    }
    expect(failures).toEqual([]);
  });
});

describe("browser-local locale preference", () => {
  beforeEach(() => {
    window.localStorage.clear();
    setLocale("ru");
    window.localStorage.clear();
  });

  it("persists only the supported locale and updates html lang", () => {
    setLocale("en");
    expect(window.localStorage.getItem(localeStorageKey)).toBe("en");
    expect(window.localStorage.length).toBe(1);
    expect(document.documentElement.lang).toBe("en");
    setLocale("ru");
    expect(document.documentElement.lang).toBe("ru");
  });

  it("falls back to RU for invalid stored values and ignores invalid writes", () => {
    window.localStorage.setItem(localeStorageKey, "unsupported");
    expect(storedLocale()).toBe("ru");
    setLocale("ru");
    window.localStorage.setItem(localeStorageKey, "unsupported");
    setLocale("unsupported" as "ru");
    expect(document.documentElement.lang).toBe("ru");
    expect(window.localStorage.getItem(localeStorageKey)).toBe("unsupported");
  });
});
