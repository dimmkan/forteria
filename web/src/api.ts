export interface User {
  id: number;
  username: string;
  email: string;
  name: string;
  state: string;
  namespace_id: number;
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
  projects?: GroupProject[];
  subgroups?: Group[];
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
}

export interface Project {
  id: number;
  namespace_path: string;
  path: string;
  name: string;
  visibility: string;
  relative_path: string;
  repository_state: string;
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

export async function api<T>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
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
  if (response.status === 204) return undefined as T;
  const body = await response.json().catch(() => ({}));
  if (!response.ok) {
    const message =
      typeof body.message === "string"
        ? body.message.replace(/^\d{3}\s*/, "")
        : `HTTP ${response.status}`;
    throw new APIError(response.status, message);
  }
  return body as T;
}

export function jsonBody(value: unknown): RequestInit {
  return { body: JSON.stringify(value) };
}
