import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { request, type APIRequestContext, type Page } from "@playwright/test";
import { locale } from "../locale";

type ResourceKind = "group" | "project";
type RegistryResource = {
  kind: ResourceKind;
  id: number;
  created_path: string;
  current_path: string;
};
type Registry = {
  run_id: string;
  locale: "ru" | "en";
  resources: RegistryResource[];
};
type OwnedResource = {
  id: number;
  full_path?: string;
  path_with_namespace?: string;
};

export const runID = required("FORTERIA_TARGET_RUN_ID");
export const registryPath = required("FORTERIA_STAGE3B_REGISTRY");
export const evidence = resolve(required("FORTERIA_STAGE3B_EVIDENCE"));
export const suffix = `${locale}-${runID}`
  .toLowerCase()
  .replace(/[^a-z0-9-]/g, "-");

function required(name: string) {
  const value = process.env[name];
  if (!value) throw new Error(`${name} is required for Stage 3B`);
  return value;
}

function writeJSON(path: string, value: unknown) {
  mkdirSync(dirname(path), { recursive: true });
  writeFileSync(path, `${JSON.stringify(value, null, 2)}\n`);
}

function readRegistry(): Registry {
  if (!existsSync(registryPath)) {
    return { run_id: runID, locale, resources: [] };
  }
  const registry = JSON.parse(readFileSync(registryPath, "utf8")) as Registry;
  if (registry.run_id !== runID || registry.locale !== locale) {
    throw new Error("Stage 3B fixture registry belongs to another locale/run");
  }
  return registry;
}

function saveRegistry(registry: Registry) {
  writeJSON(registryPath, registry);
}

async function responseJSON<T>(
  response: Awaited<ReturnType<APIRequestContext["get"]>>,
): Promise<T> {
  const text = await response.text();
  if (!response.ok()) {
    throw new Error(
      `Stage 3B API ${response.status()} ${response.url()}: ${text}`,
    );
  }
  return JSON.parse(text) as T;
}

export async function ownerSession() {
  const api = await request.newContext({
    baseURL: required("FORTERIA_BASE_URL"),
  });
  try {
    const preAuth = await responseJSON<{ csrf_token: string }>(
      await api.get("/auth/csrf"),
    );
    const login = await responseJSON<{ csrf_token: string }>(
      await api.post("/auth/login", {
        headers: { "X-CSRF-Token": preAuth.csrf_token },
        data: {
          login: "owner",
          password: required("STAGE3B_PASSWORD"),
          next: "/",
        },
      }),
    );
    return { api, csrf: login.csrf_token };
  } catch (error) {
    await api.dispose();
    throw error;
  }
}

export function fixtureName(stem: string) {
  return `${stem} ${suffix}`;
}

export function fixturePath(stem: string) {
  return `${stem}-${suffix}`;
}

export async function registerResource(
  page: Page,
  kind: ResourceKind,
  fullPath: string,
) {
  if (!fullPath.endsWith(`-${suffix}`)) {
    throw new Error(
      `Refusing to register a path outside this run: ${fullPath}`,
    );
  }
  const collection = kind === "group" ? "groups" : "projects";
  const response = await page
    .context()
    .request.get(`/api/v4/${collection}/${encodeURIComponent(fullPath)}`);
  const resource = await responseJSON<OwnedResource>(response);
  const actualPath =
    kind === "group" ? resource.full_path : resource.path_with_namespace;
  if (
    !Number.isInteger(resource.id) ||
    resource.id <= 0 ||
    actualPath !== fullPath
  ) {
    throw new Error(`Created ${kind} read-back mismatch for ${fullPath}`);
  }
  const registry = readRegistry();
  if (
    registry.resources.some(
      (item) => item.kind === kind && item.id === resource.id,
    )
  ) {
    throw new Error(
      `Duplicate Stage 3B fixture registration: ${kind}/${resource.id}`,
    );
  }
  registry.resources.push({
    kind,
    id: resource.id,
    created_path: fullPath,
    current_path: actualPath,
  });
  saveRegistry(registry);
}

const createdPath =
  /(?:^|\/)(?:created-(?:root|subgroup|agents)|partial-nested-repository)-(ru|en)(?:-|$)/i;

export async function isolationSnapshot(api: APIRequestContext) {
  const [groups, projects] = await Promise.all([
    responseJSON<OwnedResource[]>(await api.get("/api/v4/groups?per_page=100")),
    responseJSON<OwnedResource[]>(
      await api.get("/api/v4/projects?per_page=100"),
    ),
  ]);
  const matches = [
    ...groups.map((resource) => ({
      kind: "group" as const,
      id: resource.id,
      path: resource.full_path!,
    })),
    ...projects.map((resource) => ({
      kind: "project" as const,
      id: resource.id,
      path: resource.path_with_namespace!,
    })),
  ].filter((resource) => createdPath.test(resource.path));
  return {
    locale,
    run_id: runID,
    current_locale: matches.filter(
      (resource) =>
        createdPath.exec(resource.path)?.[1].toLowerCase() === locale,
    ),
    other_locale: matches.filter(
      (resource) =>
        createdPath.exec(resource.path)?.[1].toLowerCase() !== locale,
    ),
    matches,
  };
}

export function writeIsolationEvidence(
  phase: "before" | "after",
  snapshot: Awaited<ReturnType<typeof isolationSnapshot>>,
) {
  writeJSON(
    resolve(evidence, `api-isolation-${phase}-${locale}.json`),
    snapshot,
  );
}

export async function cleanupRegistry() {
  const registry = readRegistry();
  const { api, csrf } = await ownerSession();
  const results: unknown[] = [];
  try {
    for (const resource of registry.resources) {
      const collection = resource.kind === "group" ? "groups" : "projects";
      const response = await api.get(`/api/v4/${collection}/${resource.id}`);
      if (response.status() === 200) {
        const current = await responseJSON<OwnedResource>(response);
        resource.current_path =
          resource.kind === "group"
            ? current.full_path!
            : current.path_with_namespace!;
      } else if (response.status() !== 404) {
        throw new Error(
          `Failed to refresh ${resource.kind}/${resource.id}: ${response.status()}`,
        );
      }
    }
    writeJSON(resolve(evidence, `fixture-registry-${locale}.json`), registry);
    for (const kind of ["project", "group"] as const) {
      for (const resource of registry.resources.filter(
        (item) => item.kind === kind,
      )) {
        const collection = kind === "group" ? "groups" : "projects";
        const deleted = await api.delete(
          `/api/v4/${collection}/${resource.id}`,
          {
            headers: { "X-CSRF-Token": csrf },
          },
        );
        const expected = kind === "project" ? 202 : 204;
        if (deleted.status() !== expected && deleted.status() !== 404) {
          throw new Error(
            `Failed to delete owned ${kind}/${resource.id} at ${resource.current_path}: ${deleted.status()} ${await deleted.text()}`,
          );
        }
        const readBack = await api.get(`/api/v4/${collection}/${resource.id}`);
        if (readBack.status() !== 404) {
          throw new Error(
            `Owned ${kind}/${resource.id} remains after cleanup: ${readBack.status()}`,
          );
        }
        results.push({
          kind,
          id: resource.id,
          created_path: resource.created_path,
          cleanup_path: resource.current_path,
          delete_status: deleted.status(),
          read_back_status: readBack.status(),
        });
      }
    }
    const snapshot = await isolationSnapshot(api);
    writeIsolationEvidence("after", snapshot);
    writeJSON(resolve(evidence, `fixture-cleanup-${locale}.json`), {
      locale,
      run_id: runID,
      resources: results,
      remaining: snapshot.matches,
    });
    if (snapshot.matches.length !== 0) {
      throw new Error(
        `Cross-locale or current-run fixtures remain: ${JSON.stringify(snapshot.matches)}`,
      );
    }
  } finally {
    await api.dispose();
  }
}
