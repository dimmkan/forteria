import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import console from "node:console";
import process from "node:process";

const root = process.argv[2];
if (!root) throw new Error("web directory is required");
const lock = JSON.parse(readFileSync(join(root, "package-lock.json"), "utf8"));
const sections = [];
for (const [directory, entry] of Object.entries(lock.packages)) {
  if (!directory || entry.dev) continue;
  const packageDirectory = join(root, directory);
  const manifest = JSON.parse(
    readFileSync(join(packageDirectory, "package.json"), "utf8"),
  );
  const candidates = [
    "LICENSE",
    "LICENSE.md",
    "LICENSE.txt",
    "LICENCE",
    "LICENCE.md",
    "COPYING",
    "COPYING.md",
  ];
  const licenseFile = candidates.find((name) =>
    existsSync(join(packageDirectory, name)),
  );
  const canonicalLicense =
    manifest.name === "@vue/devtools-api" && manifest.version === "6.6.4"
      ? `The MIT License (MIT)\n\nCopyright (c) 2014-present Evan You\n\nPermission is hereby granted, free of charge, to any person obtaining a copy\nof this software and associated documentation files (the "Software"), to deal\nin the Software without restriction, including without limitation the rights\nto use, copy, modify, merge, publish, distribute, sublicense, and/or sell\ncopies of the Software, and to permit persons to whom the Software is\nfurnished to do so, subject to the following conditions:\n\nThe above copyright notice and this permission notice shall be included in\nall copies or substantial portions of the Software.\n\nTHE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR\nIMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,\nFITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE\nAUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER\nLIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,\nOUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN\nTHE SOFTWARE.`
      : undefined;
  if (!licenseFile && !canonicalLicense) {
    throw new Error(
      `Missing license file for ${manifest.name} ${manifest.version}`,
    );
  }
  const text = (
    licenseFile
      ? readFileSync(join(packageDirectory, licenseFile), "utf8").trim()
      : `Canonical license source: https://raw.githubusercontent.com/vuejs/vue-devtools/v6.6.4/LICENSE\n\n${canonicalLicense}`
  )
    .split("\n")
    .map((line) => line.trimEnd())
    .join("\n");
  sections.push({
    name: manifest.name,
    version: manifest.version,
    directory,
    license:
      typeof manifest.license === "string"
        ? manifest.license
        : JSON.stringify(manifest.license),
    source: entry.resolved,
    text,
  });
}
sections.sort((left, right) =>
  `${left.name} ${left.version} ${left.directory}`.localeCompare(
    `${right.name} ${right.version} ${right.directory}`,
  ),
);
const output = [
  "Frontend dependency notices for the npm production dependency inventory.",
  "Inventory: entries in web/package-lock.json without the dev flag, including nested packages.",
  "Exact versions and tarball integrity hashes are recorded in web/package-lock.json.",
  "Full applicable license and copyright texts are reproduced below.",
  "",
  ...sections.flatMap((section) => [
    "==============================================================================",
    `${section.name} ${section.version}`,
    `Package path: ${section.directory}`,
    `License: ${section.license}`,
    `Source: ${section.source}`,
    "==============================================================================",
    "",
    section.text,
    "",
  ]),
].join("\n");
writeFileSync(
  join(root, "..", "licenses", "FRONTEND_DEPENDENCIES.txt"),
  output,
);
console.log(`Wrote ${sections.length} production dependency notices`);
for (const section of sections.filter(
  (item) =>
    item.name.startsWith("@intlify/") ||
    item.name === "vue-i18n" ||
    item.name === "@vue/devtools-api",
)) {
  console.log(
    `${section.directory}: ${section.name} ${section.version} ${section.license}`,
  );
}
