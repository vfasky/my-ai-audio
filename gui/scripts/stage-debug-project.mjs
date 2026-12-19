import { cp, readdir, symlink, writeFile } from "node:fs/promises";
import { resolve, join } from "node:path";

// MyGo reads mygo.json from the project root. Stage a separate project so
// debug metadata reaches both the executable and Info.plist without ever
// rewriting the release configuration or the live source tree.
export async function stageDebugProject(source, staging) {
  const root = resolve(source);
  const config = await Bun.file(join(root, "mygo.json")).json();
  config.name += "-debug";
  config.identifier += ".debug";
  config.out = join(root, "build/debug");
  delete config.updates;
  // go:embed rejects symlinked files and directories. Copy the small resource
  // tree (including the staged helpers) while Go sources remain live links.
  await cp(join(root, "resources"), join(staging, "resources"), { recursive: true });
  await markDebugNames(join(staging, "resources/darwin"));
  for (const name of ["main.go", "go.mod", "go.sum", "internal", "firmware", "licenses", "docs"]) {
    await symlink(join(root, name), join(staging, name));
  }
  await writeFile(join(staging, "mygo.json"), JSON.stringify(config, null, 2) + "\n");
}

// The localized names Finder shows come from InfoPlist.strings: mark the
// staged copies so the debug app reads as a debug build next to the release.
export const debugSuffix = " 调试版";
async function markDebugNames(darwin) {
  let entries;
  try {
    entries = await readdir(darwin);
  } catch {
    return;
  }
  for (const entry of entries.filter(name => name.endsWith(".lproj"))) {
    const path = join(darwin, entry, "InfoPlist.strings");
    const file = Bun.file(path);
    if (!(await file.exists())) continue;
    const text = await file.text();
    await writeFile(path, text.replace(/^("CFBundle(?:Display)?Name"\s*=\s*")((?:[^"\\]|\\.)*)(";)/gm, `$1$2${debugSuffix}$3`));
  }
}

if (import.meta.main) {
  if (process.argv.length !== 4) throw new Error("usage: stage-debug-project.mjs <source> <staging>");
  await stageDebugProject(process.argv[2], process.argv[3]);
}
