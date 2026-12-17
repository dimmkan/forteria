function sanitizedBaseURL(value: string) {
  const url = new URL(value);
  url.username = "";
  url.password = "";
  url.pathname = "/";
  url.search = "";
  url.hash = "";
  return url.toString().replace(/\/$/, "");
}

export default async function targetPreflight() {
  const value = process.env.FORTERIA_BASE_URL;
  if (!value) return;

  const baseURL = sanitizedBaseURL(value);
  const role = process.env.FORTERIA_TARGET_ROLE;
  const runID = process.env.FORTERIA_TARGET_RUN_ID;
  const container = process.env.FORTERIA_TARGET_CONTAINER;
  const containerID = process.env.FORTERIA_TARGET_CONTAINER_ID;
  if (role !== "general") {
    throw new Error("standard Playwright requires the general target role");
  }
  if (!runID || !container || !containerID) {
    throw new Error(
      "FORTERIA_TARGET_RUN_ID, FORTERIA_TARGET_CONTAINER and FORTERIA_TARGET_CONTAINER_ID are required",
    );
  }

  const response = await fetch(`${baseURL}/auth/config`, {
    headers: { Accept: "application/json" },
  });
  if (!response.ok) {
    throw new Error(`standard target /auth/config returned ${response.status}`);
  }
  const config = (await response.json()) as { signup_enabled?: unknown };
  if (config.signup_enabled !== true) {
    throw new Error("standard Playwright target must have signup_enabled=true");
  }

  console.log(
    `STANDARD_PLAYWRIGHT_TARGET baseURL=${baseURL} role=${role} signup_enabled=true run_id=${runID} container=${container} container_id=${containerID}`,
  );
}
