import { test, expect } from "bun:test";
import { mkdtemp, rm, mkdir, symlink, readdir, copyFile, chmod, access } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { createHash } from "node:crypto";
import { inspectFirmware, packageFirmware } from "./package-firmware.mjs";

async function fixture(run) {
  const dir = await mkdtemp(join(tmpdir(), "go-voice-package-test-"));
  try { await run(dir); } finally { await rm(dir, { recursive: true, force: true }); }
}

for (const size of [1, 4095, 4096, 4097, 0x300000]) {
  test(`packages ${size} bytes with exact digest and layout`, () => fixture(async dir => {
    const bytes = Buffer.alloc(size, 0x42); bytes[0] = 0xe9;
    const input = join(dir, "app.bin"), output = join(dir, "firmware");
    await Bun.write(input, bytes);
    const result = await packageFirmware(input, output);
    expect(result.appSha256).toBe(createHash("sha256").update(bytes).digest("hex"));
    expect(result.appSize).toBe(size);
    expect(result.schemaVersion).toBe(1);
    expect(result.firmwareVersion).toMatch(/^\d+\.\d+\.\d+$/);
    expect(result.partitions).toEqual([
      { name: "nvs", type: 1, subtype: 2, offset: 0x9000, size: 0x6000 },
      { name: "phy_init", type: 1, subtype: 1, offset: 0xf000, size: 0x1000 },
      { name: "factory", type: 0, subtype: 0, offset: 0x10000, size: 0x300000 },
      { name: "cardid", type: 1, subtype: 2, offset: 0x356000, size: 0x4000 },
      { name: "recovery", type: 0, subtype: 32, offset: 0x700000, size: 0x100000 },
    ]);
    expect(Math.ceil((result.appOffset + size) / 4096) * 4096).toBeLessThanOrEqual(0x356000);
    expect(await Bun.file(join(output, "manifest.json")).json()).toEqual(result);
    expect(Buffer.from(await Bun.file(join(output, "go-voice-app.bin")).arrayBuffer())).toEqual(bytes);
    expect((await readdir(output)).sort()).toEqual(["go-voice-app.bin", "manifest.json"]);
  }));
}

for (const [name, bytes] of [["empty", Buffer.alloc(0)], ["bad magic", Buffer.from([0])], ["oversize", Buffer.alloc(0x300001, 0xe9)]]) {
  test(`rejects ${name} without replacing existing manifest`, () => fixture(async dir => {
    const input = join(dir, "app.bin"), output = join(dir, "firmware");
    await mkdir(output);
    await Bun.write(join(output, "manifest.json"), "existing");
    await Bun.write(input, bytes);
    await expect(packageFirmware(input, output)).rejects.toThrow();
    expect(await Bun.file(join(output, "manifest.json")).text()).toBe("existing");
    expect(await readdir(output)).toEqual(["manifest.json"]);
  }));
}

test("build pins macOS targets, cleans failed staging and preserves preexisting staging", () => fixture(async dir => {
  const gui = join(dir, "gui"), scripts = join(gui, "scripts"), commands = join(dir, "commands");
  await mkdir(scripts, { recursive: true });
  await mkdir(commands);
  await mkdir(join(gui, "resources"));
  await copyFile(resolve(import.meta.dir, "../mygo.json"), join(gui, "mygo.json"));
  const minimum = (await Bun.file(join(gui, "mygo.json")).json()).macos.minimumSystemVersion;
  const targetLog = join(dir, "target-flags.txt");
  const jiebaModule = join(dir, "gojieba");
  const dictionaries = join(jiebaModule, "deps/cppjieba/dict");
  await mkdir(dictionaries, { recursive: true });
  for (const name of ["jieba.dict.utf8", "hmm_model.utf8", "user.dict.utf8", "idf.utf8", "stop_words.utf8"]) {
    await Bun.write(join(dictionaries, name), "fixture dictionary");
  }
  const sherpaLib = join(dir, "sherpa-lib");
  await mkdir(sherpaLib, { recursive: true });
  for (const name of ["libsherpa-onnx-c-api.dylib", "libonnxruntime.dylib"]) {
    await Bun.write(join(sherpaLib, name), "fixture dylib");
  }
  await mkdir(join(dir, "build"));
  await Bun.write(join(dir, "build/FoloToy-AI-Passport.bin"), Buffer.from([0xe9]));
  await mkdir(join(dir, "main"), { recursive: true });
  await copyFile(resolve(import.meta.dir, "../../main/fw_version.h"), join(dir, "main/fw_version.h"));
  for (const name of ["build.sh", "package-firmware.mjs", "ensure-sherpa-runtime.sh"]) await copyFile(resolve(import.meta.dir, name), join(scripts, name));
  await Bun.write(join(commands, "uname"), "#!/bin/sh\necho arm64\n");
  await Bun.write(join(commands, "cargo"), '#!/bin/sh\nif [ -n "$GOVOICE_TEST_HOLD_FILE" ]; then : > "$GOVOICE_TEST_HOLD_FILE"; while [ -f "$GOVOICE_TEST_HOLD_FILE" ]; do sleep 0.02; done; fi\nprintf "%s\\n" "$MACOSX_DEPLOYMENT_TARGET" "$CGO_CFLAGS" "$CGO_CXXFLAGS" "$CGO_LDFLAGS" > "$GOVOICE_TEST_TARGET_LOG"\nexit 23\n');
  await Bun.write(join(commands, "go"), '#!/bin/sh\n[ "$1" != list ] || echo "$GOVOICE_TEST_JIEBA_MODULE"\nexit 0\n');
  for (const name of ["uname", "cargo", "go"]) await chmod(join(commands, name), 0o755);
  const build = () => Bun.spawn(["/bin/bash", join(scripts, "build.sh")], {
    env: {
      ...process.env, PATH: `${commands}:${process.env.PATH}`, WAKU_BUN_EXECUTABLE: process.execPath,
      GOVOICE_TEST_JIEBA_MODULE: jiebaModule, GOVOICE_SHERPA_LIB_DIR: sherpaLib, GOVOICE_TEST_TARGET_LOG: targetLog,
      MACOSX_DEPLOYMENT_TARGET: "27.0", CGO_CFLAGS: "-O0", CGO_CXXFLAGS: "-O0", CGO_LDFLAGS: "-g",
    },
    stdout: "ignore", stderr: "ignore",
  }).exited;
  expect(await build()).toBe(23);
  expect((await Bun.file(targetLog).text()).trim().split("\n")).toEqual([
    minimum, `-O0 -mmacosx-version-min=${minimum}`, `-O0 -mmacosx-version-min=${minimum}`, `-g -mmacosx-version-min=${minimum}`,
  ]);
  await expect(access(join(gui, "firmware"))).rejects.toThrow();
  await expect(access(join(gui, "resources/jieba"))).rejects.toThrow();
  await expect(access(join(gui, "resources/sherpa"))).rejects.toThrow();
  await mkdir(join(gui, "resources/jieba"));
  await Bun.write(join(gui, "resources/jieba/owned.txt"), "keep dictionary");
  expect(await build()).toBe(1);
  expect(await Bun.file(join(gui, "resources/jieba/owned.txt")).text()).toBe("keep dictionary");
  await rm(join(gui, "resources/jieba"), { recursive: true });
  await mkdir(join(gui, "firmware"));
  await Bun.write(join(gui, "firmware/owned.txt"), "keep");
  expect(await build()).toBe(1);
  expect(await Bun.file(join(gui, "firmware/owned.txt")).text()).toBe("keep");

  const dead = Bun.spawn(["/usr/bin/true"]);
  await dead.exited;
  await mkdir(join(gui, "build"), { recursive: true });
  await Bun.write(join(gui, "build/.staging-pid"), `${dead.pid}\n`);
  // Even with a stale owner marker, unknown files in firmware must never be deleted.
  expect(await build()).toBe(1);
  expect(await Bun.file(join(gui, "firmware/owned.txt")).text()).toBe("keep");
  await rm(join(gui, "firmware/owned.txt"));

  // Active owner PID must not be reclaimed while a live session owns staging.
  await Bun.write(join(gui, "firmware/manifest.json"), "{}");
  await Bun.write(join(gui, "build/.staging-pid"), `${process.pid}\n`);
  expect(await build()).toBe(1);
  expect(await Bun.file(join(gui, "firmware/manifest.json")).text()).toBe("{}");

  // Dead owner PID with only known staged artifacts is safely reclaimed.
  await mkdir(join(gui, "resources/jieba"));
  await Bun.write(join(gui, "resources/jieba/jieba.dict.utf8"), "stale dictionary");
  await mkdir(join(gui, "resources/sherpa"));
  await Bun.write(join(gui, "resources/sherpa/libsherpa-onnx-c-api.dylib"), "stale dylib");
  await Bun.write(join(gui, "build/.staging-pid"), `${dead.pid}\n`);
  expect(await build()).toBe(23);
  await expect(access(join(gui, "firmware"))).rejects.toThrow();
  await expect(access(join(gui, "resources/jieba"))).rejects.toThrow();
  await expect(access(join(gui, "resources/sherpa"))).rejects.toThrow();
  await expect(access(join(gui, "build/.staging-pid"))).rejects.toThrow();

  // SIGHUP (e.g. closing the terminal running bun dev) runs EXIT cleanup.
  const holdFile = join(dir, "cargo-hold");
  const hupChild = Bun.spawn(["/bin/bash", join(scripts, "build.sh")], {
    env: {
      ...process.env, PATH: `${commands}:${process.env.PATH}`, WAKU_BUN_EXECUTABLE: process.execPath,
      GOVOICE_TEST_JIEBA_MODULE: jiebaModule, GOVOICE_SHERPA_LIB_DIR: sherpaLib, GOVOICE_TEST_TARGET_LOG: targetLog, GOVOICE_TEST_HOLD_FILE: holdFile,
    },
    stdout: "ignore", stderr: "ignore",
  });
  while (!(await Bun.file(holdFile).exists())) await Bun.sleep(10);
  await access(join(gui, "firmware"));
  await access(join(gui, "resources/jieba"));
  await access(join(gui, "resources/sherpa"));
  hupChild.kill("SIGHUP");
  await rm(holdFile, { force: true });
  expect(await hupChild.exited).toBe(130);
  await expect(access(join(gui, "firmware"))).rejects.toThrow();
  await expect(access(join(gui, "resources/jieba"))).rejects.toThrow();
  await expect(access(join(gui, "resources/sherpa"))).rejects.toThrow();
  await expect(access(join(gui, "build/.staging-pid"))).rejects.toThrow();
}));

test("packaged resource verifier rejects tampered manifest and image", () => fixture(async dir => {
  const input = join(dir, "app.bin"), output = join(dir, "firmware");
  await Bun.write(input, Buffer.from([0xe9, 1, 2]));
  await packageFirmware(input, output);
  const verify = () => Bun.spawn([process.execPath, resolve(import.meta.dir, "verify-packaged-firmware.mjs"), dir], { stdout: "ignore", stderr: "ignore" }).exited;
  expect(await verify()).toBe(0);
  const manifestPath = join(output, "manifest.json");
  const manifest = await Bun.file(manifestPath).json();
  await Bun.write(manifestPath, JSON.stringify({ ...manifest, appSha256: "0".repeat(64) }));
  expect(await verify()).not.toBe(0);
  await Bun.write(manifestPath, JSON.stringify(manifest));
  await Bun.write(join(output, "go-voice-app.bin"), Buffer.from([0xe9, 3, 4]));
  expect(await verify()).not.toBe(0);
}));

test("rejects missing files, directories and symlinks", () => fixture(async dir => {
  await expect(inspectFirmware(join(dir, "missing"))).rejects.toThrow();
  await expect(inspectFirmware(dir)).rejects.toThrow();
  const input = join(dir, "app.bin"), link = join(dir, "link.bin");
  await Bun.write(input, Buffer.from([0xe9]));
  await symlink(input, link);
  await expect(inspectFirmware(link)).rejects.toThrow();
}));
