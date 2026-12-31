import { spawnSync } from 'node:child_process';
import { chmodSync, mkdirSync, rmSync, statSync } from 'node:fs';
import { join, resolve } from 'node:path';

const desktopDir = resolve(import.meta.dirname, '..');
const repoRoot = resolve(desktopDir, '..', '..');
const baseOutDir = join(desktopDir, 'resources', 'bin');

function parseArg(name, fallback) {
  const idx = process.argv.indexOf(`--${name}`);
  if (idx >= 0 && process.argv[idx + 1]) {
    return process.argv[idx + 1];
  }
  return fallback;
}

const nodePlatform = parseArg('platform', process.platform);
const rawArches = parseArg('arch', 'arm64,x64');
const arches = rawArches
  .split(',')
  .map((item) => item.trim())
  .filter(Boolean);

const PLATFORM_MAP = {
  darwin: { goos: 'darwin', builderOs: 'mac', ext: '' },
  mac: { goos: 'darwin', builderOs: 'mac', ext: '' },
  win32: { goos: 'windows', builderOs: 'win', ext: '.exe' },
  win: { goos: 'windows', builderOs: 'win', ext: '.exe' },
  linux: { goos: 'linux', builderOs: 'linux', ext: '' },
};

const ARCH_MAP = {
  arm64: { goarch: 'arm64', builderArch: 'arm64' },
  x64: { goarch: 'amd64', builderArch: 'x64' },
  amd64: { goarch: 'amd64', builderArch: 'x64' },
};

const plat = PLATFORM_MAP[nodePlatform];
if (!plat) {
  console.error(`Unsupported target platform: ${nodePlatform}`);
  process.exit(1);
}

for (const archKey of arches) {
  const arch = ARCH_MAP[archKey];
  if (!arch) {
    console.error(`Unsupported target arch: ${archKey}`);
    process.exit(1);
  }

  const outDir = join(baseOutDir, `${plat.builderOs}-${arch.builderArch}`);
  rmSync(outDir, { recursive: true, force: true });
  mkdirSync(outDir, { recursive: true });

  const targets = [
    { name: `solomast${plat.ext}`, pkg: './cmd/solomast', tags: 'clientonly' },
    { name: `solomast-device${plat.ext}`, pkg: './cmd/device', tags: '' },
  ];

  for (const target of targets) {
    const dest = join(outDir, target.name);
    const args = ['build', '-trimpath', '-ldflags=-s -w'];
    if (target.tags) {
      args.push('-tags', target.tags);
    }
    args.push('-o', dest, target.pkg);

    console.log(
      `[stage-binaries] Building ${plat.builderOs}-${arch.builderArch}/${target.name} (${plat.goos}/${arch.goarch})...`,
    );
    const res = spawnSync('go', args, {
      cwd: repoRoot,
      stdio: 'inherit',
      env: {
        ...process.env,
        CGO_ENABLED: '0',
        GOOS: plat.goos,
        GOARCH: arch.goarch,
      },
    });
    if (res.status !== 0) {
      process.exit(res.status ?? 1);
    }
    if (plat.goos !== 'windows') {
      chmodSync(dest, 0o755);
    }
    const sizeMB = (statSync(dest).size / (1024 * 1024)).toFixed(2);
    console.log(`[stage-binaries] Ready: ${dest} (${sizeMB} MB)`);
  }
}
