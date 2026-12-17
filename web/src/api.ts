export interface User {
  id: number;
  username: string;
  email: string;
  name: string;
  state: string;
  namespace_id: number;
}

export interface GroupAncestor {
  id: number;
  name: string;
  path: string;
  full_path: string;
  web_url: string;
}

export interface Group {
  id: number;
  parent_id: number | null;
  name: string;
  path: string;
  full_path: string;
  full_name: string;
  visibility: string;
  depth: number;
  web_url: string;
  access_level?: number;
  subgroup_count: number;
  project_count: number;
  can_create_subgroup: boolean;
  can_create_project: boolean;
  can_leave_group: boolean;
  ancestors: GroupAncestor[];
  ancestors_truncated?: boolean;
  projects?: GroupProject[];
  subgroups?: Group[];
}

export interface GroupChild {
  id: number;
  parent_id: number | null;
  kind: "group" | "project";
  name: string;
  path: string;
  full_path: string;
  visibility: "private" | "internal" | "public";
  web_url: string;
  avatar_url: string;
  updated_at: string;
  subgroup_count: number;
  project_count: number;
  children_count: number;
  has_children: boolean;
  is_match: boolean;
}

export interface GroupProject {
  id: number;
  name: string;
  path: string;
  visibility: string;
  web_url: string;
}

export interface Member {
  id: number;
  user_id: number;
  username: string;
  name: string;
  access_level: number;
  created_at: string;
}

export interface Namespace {
  id: number;
  kind: string;
  name: string;
  path: string;
  full_path: string;
  visibility: string;
  access_level: number;
  namespace_ancestors: GroupAncestor[];
  namespace_ancestors_truncated: boolean;
}

export interface Project {
  id: number;
  namespace_id: number;
  namespace_path: string;
  namespace_name: string;
  namespace_kind: string;
  namespace_visibility: "private" | "internal" | "public";
  namespace_ancestors?: GroupAncestor[];
  namespace_ancestors_truncated?: boolean;
  root_namespace_id?: number;
  path: string;
  path_with_namespace: string;
  name: string;
  description: string;
  visibility: "private" | "internal" | "public";
  default_branch?: string;
  web_url: string;
  http_url_to_repo: string;
  relative_path: string;
  repository_state: "creating" | "ready" | "failed" | "deleting" | "deleted";
  last_error_code?: string;
  access_level?: number;
  created_at: string;
  updated_at: string;
}

export interface Commit {
  id: string;
  short_id: string;
  created_at: string;
  parent_ids: string[];
  title: string;
  message: string;
  author_name: string;
  author_email: string;
  authored_date: string;
  committer_name: string;
  committer_email: string;
  committed_date: string;
  web_url: string;
}

export interface Branch {
  name: string;
  commit: Commit;
  default: boolean;
  web_url: string;
}

export interface Tag {
  name: string;
  target: string;
  commit: Commit;
}

export interface TreeEntry {
  id: string;
  name: string;
  type: "tree" | "blob" | "commit";
  path: string;
  mode: string;
  last_commit?: Commit;
}

export interface BlobPreview {
  id: string;
  path: string;
  size: number;
  binary: boolean;
  large: boolean;
  content: string;
}

export interface APIPage<T> {
  items: T[];
  total: number;
  totalPages: number;
  nextPage: number | null;
  previousPage: number | null;
  nextPageToken: string;
}

export class APIError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

let csrfToken = "";

export function setCSRFToken(value: string) {
  csrfToken = value;
}

async function request(path: string, options: RequestInit): Promise<Response> {
  const method = (options.method || "GET").toUpperCase();
  const headers = new Headers(options.headers);
  if (options.body && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  if (csrfToken && ["POST", "PUT", "PATCH", "DELETE"].includes(method)) {
    headers.set("X-CSRF-Token", csrfToken);
  }
  const response = await fetch(path, {
    ...options,
    headers,
    credentials: "same-origin",
  });
  if (!response.ok) {
    const body = await response.json().catch(() => ({}));
    const message =
      typeof body.message === "string"
        ? body.message.replace(/^\d{3}\s*/, "")
        : `HTTP ${response.status}`;
    throw new APIError(response.status, message);
  }
  return response;
}

export async function api<T>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
  const response = await request(path, options);
  if (response.status === 204) return undefined as T;
  return (await response.json().catch(() => ({}))) as T;
}

function numericHeader(headers: Headers, name: string): number | null {
  const value = headers.get(name);
  if (!value) return null;
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : null;
}

export async function apiPage<T>(
  path: string,
  options: RequestInit = {},
): Promise<APIPage<T>> {
  const response = await request(path, options);
  const items = (await response.json()) as T[];
  return {
    items,
    total: numericHeader(response.headers, "x-total") ?? items.length,
    totalPages: numericHeader(response.headers, "x-total-pages") ?? 1,
    nextPage: numericHeader(response.headers, "x-next-page"),
    previousPage: numericHeader(response.headers, "x-prev-page"),
    nextPageToken: response.headers.get("x-next-page-token") ?? "",
  };
}

export function jsonBody(value: unknown): RequestInit {
  return { body: JSON.stringify(value) };
}
