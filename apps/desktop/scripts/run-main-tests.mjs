import { spawnSync } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { builtinModules } from 'node:module';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { build } from 'vite';

const outDir = mkdtempSync(join(tmpdir(), 'solomast-desktop-test-'));

try {
  await build({
    logLevel: 'silent',
    // The temporary test bundle runs outside the workspace dependency tree.
    ssr: { noExternal: ['zod'] },
    build: {
      outDir,
      emptyOutDir: true,
      ssr: resolve('src/main/desktop-main.test.ts'),
      target: 'node22',
      rollupOptions: {
        external: [...builtinModules, ...builtinModules.map((mod) => `node:${mod}`), 'electron'],
        output: {
          format: 'esm',
          entryFileNames: 'desktop-main.test.mjs',
        },
      },
    },
  });

  const res = spawnSync(process.execPath, ['--test', join(outDir, 'desktop-main.test.mjs')], {
    stdio: 'inherit',
  });
  process.exitCode = res.status ?? 1;
} finally {
  rmSync(outDir, { recursive: true, force: true });
}
