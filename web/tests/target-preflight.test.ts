import { afterEach, describe, expect, it, vi } from "vitest";
import targetPreflight from "./browser/target-preflight";

function targetEnvironment() {
  vi.stubEnv(
    "FORTERIA_BASE_URL",
    "http://127.0.0.1:18093/projects?token=secret#fragment",
  );
  vi.stubEnv("FORTERIA_TARGET_ROLE", "general");
  vi.stubEnv("FORTERIA_TARGET_RUN_ID", "run-123");
  vi.stubEnv("FORTERIA_TARGET_CONTAINER", "forteria-standard-run-123");
  vi.stubEnv("FORTERIA_TARGET_CONTAINER_ID", "container-123");
}

describe("standard Playwright target preflight", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.restoreAllMocks();
  });

  it("accepts only the signup-enabled general target and logs sanitized identity", async () => {
    targetEnvironment();
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(JSON.stringify({ signup_enabled: true }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    const log = vi.spyOn(console, "log").mockImplementation(() => {});

    await targetPreflight();

    expect(fetchMock).toHaveBeenCalledWith(
      "http://127.0.0.1:18093/auth/config",
      { headers: { Accept: "application/json" } },
    );
    expect(log).toHaveBeenCalledWith(
      "STANDARD_PLAYWRIGHT_TARGET baseURL=http://127.0.0.1:18093 role=general signup_enabled=true run_id=run-123 container=forteria-standard-run-123 container_id=container-123",
    );
    expect(log.mock.calls[0][0]).not.toContain("secret");
  });

  it("rejects a bootstrap signup-disabled target before running tests", async () => {
    targetEnvironment();
    vi.stubEnv("FORTERIA_TARGET_ROLE", "bootstrap");
    const fetchMock = vi.spyOn(globalThis, "fetch");

    await expect(targetPreflight()).rejects.toThrow("general target role");
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("rejects signup_enabled=false on a general target", async () => {
    targetEnvironment();
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(JSON.stringify({ signup_enabled: false }), { status: 200 }),
    );

    await expect(targetPreflight()).rejects.toThrow("signup_enabled=true");
  });

  it("requires a tracked run and container identity", async () => {
    targetEnvironment();
    vi.stubEnv("FORTERIA_TARGET_RUN_ID", "");

    await expect(targetPreflight()).rejects.toThrow("FORTERIA_TARGET_RUN_ID");
  });
});
