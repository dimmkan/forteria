import { i18n } from "./i18n";

export function encodeWebPath(value: string): string {
  return value.split("/").map(encodeURIComponent).join("/");
}

export function groupRoot(fullPath: string): string {
  return `/groups/${encodeWebPath(fullPath)}`;
}

export function groupSectionPath(
  fullPath: string,
  section: "members" | "settings",
): string {
  return `${groupRoot(fullPath)}/${section}`;
}

export function groupAPIPath(identifier: string | number): string {
  return `/api/v4/groups/${encodeURIComponent(String(identifier))}`;
}

export function resourceInitials(name: string): string {
  return Array.from(name.trim() || "?")
    .slice(0, 2)
    .join("")
    .toUpperCase();
}

export function visibilityLabel(visibility: string): string {
  switch (visibility) {
    case "public":
      return i18n.global.t("common.publicItem");
    case "internal":
      return i18n.global.t("common.internalItem");
    default:
      return i18n.global.t("common.privateItem");
  }
}
