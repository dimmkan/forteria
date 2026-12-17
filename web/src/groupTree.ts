import type { GroupChild } from "./api";

export interface GroupTreeNode extends GroupChild {
  children: GroupTreeNode[];
  expanded: boolean;
  loaded: boolean;
  loading: boolean;
  error: string;
  page: number;
  total: number;
  requestID: number;
}

export function treeNode(item: GroupChild): GroupTreeNode {
  return {
    ...item,
    children: [],
    expanded: false,
    loaded: false,
    loading: false,
    error: "",
    page: 1,
    total: item.children_count,
    requestID: 0,
  };
}
