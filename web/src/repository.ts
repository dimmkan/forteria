import type { Branch, Tag } from "./api";
import { currentLocale } from "./i18n";

export type ProjectAction =
  | "overview"
  | "tree"
  | "blob"
  | "commits"
  | "commit"
  | "settings"
  | "unknown";

export interface ParsedProjectRoute {
  projectPath: string;
  action: ProjectAction;
  tail: string;
}

export interface ResolvedRef {
  ref: string;
  path: string;
  type: "heads" | "tags" | "commit" | "";
}

export function encodePath(value: string): string {
  return value.split("/").map(encodeURIComponent).join("/");
}

export function projectRoot(projectPath: string): string {
  return `/${encodePath(projectPath)}`;
}

export function projectAPIPath(projectPath: string): string {
  return `/api/v4/projects/${encodeURIComponent(projectPath)}`;
}

export function parseProjectRoute(value: string): ParsedProjectRoute {
  const marker = value.indexOf("/-/");
  if (marker < 0) {
    return { projectPath: value, action: "overview", tail: "" };
  }
  const projectPath = value.slice(0, marker);
  const route = value.slice(marker + 3);
  const separator = route.indexOf("/");
  const section = separator < 0 ? route : route.slice(0, separator);
  const tail = separator < 0 ? "" : route.slice(separator + 1);
  if (section === "tree" || section === "blob" || section === "commits") {
    return { projectPath, action: section, tail };
  }
  if (section === "commit") {
    return { projectPath, action: "commit", tail };
  }
  if (route === "settings" || route === "settings/general") {
    return { projectPath, action: "settings", tail: "" };
  }
  return { projectPath, action: "unknown", tail: route };
}

export function repositoryPath(
  projectPath: string,
  action: "tree" | "blob" | "commits",
  ref: string,
  path = "",
  refType = "",
): string {
  const suffix = path ? `/${encodePath(path)}` : "";
  const query =
    refType === "heads" || refType === "tags" ? `?ref_type=${refType}` : "";
  return `${projectRoot(projectPath)}/-/${action}/${encodePath(ref)}${suffix}${query}`;
}

export function resolveRef(
  tail: string,
  branches: Branch[],
  tags: Tag[],
  requestedType = "",
  allowPath = true,
): ResolvedRef {
  const candidates = [
    ...branches.map((branch) => ({
      name: branch.name,
      type: "heads" as const,
    })),
    ...tags.map((tag) => ({ name: tag.name, type: "tags" as const })),
  ]
    .filter((candidate) => !requestedType || candidate.type === requestedType)
    .filter((candidate) =>
      allowPath
        ? tail === candidate.name || tail.startsWith(`${candidate.name}/`)
        : tail === candidate.name,
    )
    .sort(
      (left, right) =>
        right.name.length - left.name.length ||
        left.type.localeCompare(right.type),
    );
  if (candidates.length) {
    const selected = candidates[0];
    return {
      ref: selected.name,
      type: selected.type,
      path: allowPath
        ? tail.slice(selected.name.length).replace(/^\//, "")
        : "",
    };
  }
  const separator = tail.indexOf("/");
  const possibleSHA = separator < 0 ? tail : tail.slice(0, separator);
  if (/^[0-9a-f]{40}$/i.test(possibleSHA)) {
    return {
      ref: possibleSHA,
      type: "commit",
      path: allowPath && separator >= 0 ? tail.slice(separator + 1) : "",
    };
  }
  return { ref: tail, path: "", type: "" };
}

export function validRepositoryRoutePath(value: string): boolean {
  if (
    !value ||
    value.startsWith("/") ||
    value.endsWith("/") ||
    value.includes("\\") ||
    value.includes("\0")
  ) {
    return value === "";
  }
  return value
    .split("/")
    .every((part) => part && part !== "." && part !== "..");
}

export function repositoryFileURL(
  projectID: number,
  filePath: string,
  ref: string,
  kind: "raw" | "metadata",
  inline = false,
): string {
  const query = new URLSearchParams({ ref });
  if (inline) query.set("inline", "1");
  return `/api/v4/projects/${projectID}/repository/files/${encodePath(filePath)}/${kind}?${query}`;
}

export function formatDate(value: string): string {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat(currentLocale(), {
    dateStyle: "medium",
    timeStyle: "short",
  }).format(date);
}
