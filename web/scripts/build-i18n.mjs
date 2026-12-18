import { spawnSync } from "node:child_process";
import console from "node:console";
import process from "node:process";

for (const locale of ["ru", "en"]) {
  const windows = process.platform === "win32";
  const result = spawnSync(
    windows ? process.env.ComSpec || "cmd.exe" : "npm",
    windows ? ["/d", "/s", "/c", "npm run build"] : ["run", "build"],
    {
      cwd: process.cwd(),
      env: { ...process.env, VITE_FORTERIA_LOCALE: locale },
      encoding: "utf8",
    },
  );
  if (result.error) throw result.error;
  process.stdout.write(result.stdout || "");
  process.stderr.write(result.stderr || "");
  if (result.status !== 0) process.exit(result.status ?? 1);
  const output = `${result.stdout}\n${result.stderr}`;
  if (/\[intlify\].*(?:Not found|missing)|raw translation key/i.test(output)) {
    throw new Error(`Locale build emitted a missing-key warning: ${locale}`);
  }
  console.log(`I18N_BUILD_PASS locale=${locale}`);
}
