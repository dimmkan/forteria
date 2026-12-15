import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useAuthStore } from "../src/stores/auth";

function response(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("browser auth store", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.restoreAllMocks();
    window.localStorage.clear();
  });

  it("restores a session and keeps credentials out of web storage", async () => {
    const user = {
      id: 1,
      username: "alice",
      email: "a@example.com",
      name: "Alice",
      state: "active",
      namespace_id: 1,
    };
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockImplementation(async (input) => {
        const url = String(input);
        if (url === "/api/v4/user") return response(user);
        if (url === "/auth/csrf")
          return response({ csrf_token: "memory-only-csrf" });
        throw new Error(`unexpected ${url}`);
      });
    const auth = useAuthStore();
    await auth.initialize();
    expect(auth.user?.username).toBe("alice");
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(window.localStorage.length).toBe(0);
    expect(window.sessionStorage.length).toBe(0);
  });

  it("rotates credentials on login and clears state on logout", async () => {
    const user = {
      id: 1,
      username: "alice",
      email: "a@example.com",
      name: "Alice",
      state: "active",
      namespace_id: 1,
      csrf_token: "new-csrf",
      next: "/groups",
    };
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockImplementation(async (input, init) => {
        const url = String(input);
        if (url === "/auth/login") return response(user);
        if (url === "/auth/logout") {
          expect(new Headers(init?.headers).get("X-CSRF-Token")).toBe(
            "new-csrf",
          );
          return new Response(null, { status: 204 });
        }
        throw new Error(`unexpected ${url}`);
      });
    const auth = useAuthStore();
    await expect(
      auth.login("alice", "secret-password", "/groups"),
    ).resolves.toBe("/groups");
    await auth.logout();
    expect(auth.user).toBeNull();
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });
});
