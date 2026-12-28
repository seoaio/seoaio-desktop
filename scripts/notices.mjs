// Writes THIRD_PARTY_NOTICES.md: the licenses of the code from others that the app contains, which the
// licenses ask to pass on with every copy of the program.
// Usage, in the folder of the repository, after `go mod download` and `npm ci` in frontend:
//   node scripts/notices.mjs          writes the file
//   node scripts/notices.mjs --check  fails when the file is not up to date
import { execFileSync } from "node:child_process";
import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const output = path.join(root, "THIRD_PARTY_NOTICES.md");
const legal = /^(licen[cs]e|copying|notice)(\.(md|txt|markdown))?$/i;

/** The license and notice texts in a folder, in a stable order. */
function texts(dir) {
  return readdirSync(dir)
    .filter((name) => legal.test(name))
    .sort()
    .map((name) => readFileSync(path.join(dir, name), "utf8").trim());
}

/** Go: the standard library and the modules of the packages in the app, on every system it is built for. */
function goModules() {
  const systems = [
    ["darwin", "arm64"],
    ["darwin", "amd64"],
    ["windows", "amd64"],
    ["linux", "amd64"],
  ];
  const modules = new Map();
  for (const [goos, goarch] of systems) {
    const list = execFileSync(
      "go",
      ["list", "-tags", "webkit2_41", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}", "."],
      { cwd: root, encoding: "utf8", env: { ...process.env, GOOS: goos, GOARCH: goarch, CGO_ENABLED: "1" } },
    );
    for (const line of list.split("\n").filter(Boolean)) {
      const [name, version, dir] = line.split("\t");
      modules.set(name, { name, version, dir });
    }
  }
  const goroot = execFileSync("go", ["env", "GOROOT"], { cwd: root, encoding: "utf8" }).trim();
  const go = execFileSync("go", ["env", "GOVERSION"], { cwd: root, encoding: "utf8" }).trim();
  return [
    { name: "Go standard library", version: go, texts: texts(goroot) },
    ...[...modules.values()]
      .sort((a, b) => a.name.localeCompare(b.name))
      .map(({ name, version, dir }) => ({ name, version, texts: texts(dir) })),
  ];
}

/**
 * npm: the dependencies of the interface and what they need. Tailwind CSS too, whose base styles are
 * part of the built CSS.
 */
function npmPackages() {
  const modules = path.join(root, "frontend", "node_modules");
  const start = Object.keys(JSON.parse(readFileSync(path.join(root, "frontend", "package.json"), "utf8")).dependencies);
  const seen = new Map();
  const queue = [...start, "tailwindcss"];
  while (queue.length > 0) {
    const name = queue.shift();
    if (seen.has(name)) continue;
    const dir = path.join(modules, name);
    const pkg = JSON.parse(readFileSync(path.join(dir, "package.json"), "utf8"));
    seen.set(name, { name, version: pkg.version, license: pkg.license, texts: texts(dir) });
    queue.push(...Object.keys(pkg.dependencies ?? {}));
  }
  return [...seen.values()].sort((a, b) => a.name.localeCompare(b.name));
}

/** Data of others in the app: the catalog of places in internal/directory/directories.json and their icons. */
function dataSets() {
  return [
    {
      name: "backlink-launchpad site catalog by Wriai, https://github.com/BoxiBoxi/backlink-launchpad",
      version: "downloaded 2026-12-23",
      license: "MIT",
      texts: texts(path.join(root, "internal", "directory", "third_party", "backlink-launchpad")),
    },
    {
      name: "Icons of the places in the catalog",
      version: "fetched 2026-12-23",
      license: "",
      texts: texts(path.join(root, "internal", "directory", "third_party", "logos")),
    },
    {
      name: "Logos of the AI tools",
      version: "fetched 2026-12-28",
      license: "",
      texts: texts(path.join(root, "internal", "directory", "third_party", "tools")),
    },
  ];
}

function section({ name, version, license, texts: found }) {
  if (found.length === 0) throw new Error(`${name} ${version}: no license file found`);
  const head = `## ${name} ${version}${license ? ` (${license})` : ""}`;
  return [head, ...found.map((text) => "```text\n" + text.replaceAll("```", "'''") + "\n```")].join("\n\n");
}

const notices = [
  "# Third-party notices",
  "SEOAIO Desktop contains the following software and data of other authors. Their licenses follow. " +
    "This file is written by `node scripts/notices.mjs`.",
  "# Go",
  ...goModules().map(section),
  "# npm",
  ...npmPackages().map(section),
  "# Data",
  ...dataSets().map(section),
].join("\n\n") + "\n";

if (process.argv.includes("--check")) {
  const current = readFileSync(output, "utf8");
  if (current !== notices) {
    console.error("THIRD_PARTY_NOTICES.md is out of date: run node scripts/notices.mjs");
    process.exit(1);
  }
} else {
  writeFileSync(output, notices);
}
