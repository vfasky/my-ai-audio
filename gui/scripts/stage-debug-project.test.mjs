import { test, expect } from "bun:test";
import { mkdtemp, rm, readlink, lstat } from "node:fs/promises";
import { tmpdir } from "node:os";
import { resolve, join } from "node:path";
import { stageDebugProject } from "./stage-debug-project.mjs";

// Finder shows a localized name only when Info.plist keeps the bundle's file
// name; the release bundle stays go-voice.app so that updates replace it.
test("release config names the app 伊言 through localized strings", async () => {
  const config = await Bun.file(resolve(import.meta.dir, "../mygo.json")).json();
  expect(config.name).toBe("go-voice");
  expect(config.macos.infoPlist.CFBundleDisplayName).toBeUndefined();
  expect(config.macos.infoPlist.LSHasLocalizedDisplayName).toBe(true);
  expect(config.macos.dmgTitle).toBe("伊言");
  for (const lproj of ["zh-Hans.lproj", "en.lproj"]) {
    const strings = await Bun.file(resolve(import.meta.dir, "../resources/darwin", lproj, "InfoPlist.strings")).text();
    expect(strings).toContain('"CFBundleDisplayName" = "伊言";');
    expect(strings).toContain('"CFBundleName" = "伊言";');
  }
});

test("debug packaging isolates the name, identifier and updater without modifying release config", async () => {
  const source = resolve(import.meta.dir, "..");
  const before = await Bun.file(join(source, "mygo.json")).text();
  const staging = await mkdtemp(join(tmpdir(), "go-voice-debug-test-"));
  try {
    await stageDebugProject(source, staging);
    const production = JSON.parse(before);
    const debug = await Bun.file(join(staging, "mygo.json")).json();
    expect(debug.name).toBe("go-voice-debug");
    expect(debug.identifier).toBe("yz.sh.mygo-go-voice.debug");
    expect(debug.version).toBe(production.version);
    expect(debug.updates).toBeUndefined();
    expect(debug.out).toBe(join(source, "build/debug"));
    expect(debug.macos.helperEntitlements).toEqual(production.macos.helperEntitlements);
    expect(await readlink(join(staging, "internal"))).toBe(join(source, "internal"));
    expect((await lstat(join(staging, "resources"))).isDirectory()).toBe(true);
    expect((await lstat(join(staging, "resources/icon.png"))).isFile()).toBe(true);
    expect(await Bun.file(join(source, "mygo.json")).text()).toBe(before);
    // Finder shows the localized names: the debug copies say debug, the
    // release files stay untouched.
    for (const lproj of ["zh-Hans.lproj", "en.lproj"]) {
      const strings = await Bun.file(join(staging, "resources/darwin", lproj, "InfoPlist.strings")).text();
      expect(strings).toContain('"CFBundleDisplayName" = "伊言 调试版";');
      expect(strings).toContain('"CFBundleName" = "伊言 调试版";');
      const release = await Bun.file(join(source, "resources/darwin", lproj, "InfoPlist.strings")).text();
      expect(release).toContain('"CFBundleDisplayName" = "伊言";');
    }
  } finally {
    await rm(staging, { recursive: true, force: true });
  }
});
