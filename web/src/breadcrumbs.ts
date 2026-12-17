import type { GroupAncestor } from "./api";
import type { BreadcrumbItem } from "./components/AppBreadcrumbs.vue";
import { groupRoot } from "./group";

export function ancestorBreadcrumbs(
  ancestors: readonly GroupAncestor[],
  truncated: boolean,
): BreadcrumbItem[] {
  return [
    ...(truncated ? [{ text: "…" }] : []),
    ...ancestors.map((ancestor) => ({
      text: ancestor.name,
      to: groupRoot(ancestor.full_path),
    })),
  ];
}
