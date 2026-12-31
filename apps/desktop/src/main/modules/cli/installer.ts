import { execFile } from 'node:child_process';
import { constants as fsConstants } from 'node:fs';
import { access, copyFile, mkdir, rm, symlink } from 'node:fs/promises';
import { join } from 'node:path';
import { promisify } from 'node:util';
import type { CliStatus } from '@solomast/desktop-bridge';
import { app } from 'electron';

import type { PlatformAdapter } from '../../platform';

const execFileAsync = promisify(execFile);

async function isExecutable(targetPath: string): Promise<boolean> {
  try {
    await access(targetPath, fsConstants.X_OK);
    return true;
  } catch {
    return false;
  }
}

async function readCliVersion(binaryPath: string): Promise<string | null> {
  try {
    const { stdout } = await execFileAsync(binaryPath, ['version'], { timeout: 3000 });
    return stdout.trim() || null;
  } catch {
    return null;
  }
}

/** Manages detection and user-PATH installation of the bundled solomast Go CLI. */
export class CliInstallerService {
  constructor(private readonly platform: PlatformAdapter) {}

  async resolveBundledPath(): Promise<string | null> {
    const binName = this.platform.getBinaryName('solomast');
    const candidates = [
      process.env.SOLOMAST_CLI_BIN,
      join(process.resourcesPath || '', 'bin', binName),
      join(app.getAppPath(), '..', '..', 'bin', binName),
    ].filter((value): value is string => Boolean(value));

    for (const candidate of candidates) {
      if (await isExecutable(candidate)) {
        return candidate;
      }
    }
    return null;
  }

  async getStatus(): Promise<CliStatus> {
    const bundledPath = await this.resolveBundledPath();
    const binName = this.platform.getBinaryName('solomast');
    const installTarget = join(this.platform.getCliInstallDir(), binName);
    const installedInTarget = await isExecutable(installTarget);

    let activePath: string | null = installedInTarget ? installTarget : null;
    if (!activePath) {
      try {
        const lookupCmd = this.platform.id === 'win32' ? 'where' : 'which';
        const { stdout } = await execFileAsync(lookupCmd, ['solomast'], { timeout: 2500 });
        activePath = stdout.trim().split(/\r?\n/)[0] || null;
      } catch {
        activePath = null;
      }
    }

    const versionSource = activePath ?? bundledPath;
    const version = versionSource ? await readCliVersion(versionSource) : null;

    return {
      bundledAvailable: bundledPath !== null,
      bundledPath,
      installedInPath: activePath !== null,
      installPath: activePath,
      version,
    };
  }

  async install(): Promise<CliStatus> {
    const bundledPath = await this.resolveBundledPath();
    if (!bundledPath) {
      throw new Error('Bundled solomast CLI binary was not found in this desktop installation.');
    }

    const installDir = this.platform.getCliInstallDir();
    const targetPath = join(installDir, this.platform.getBinaryName('solomast'));
    await mkdir(installDir, { recursive: true, mode: 0o755 });
    await rm(targetPath, { force: true });

    if (this.platform.id === 'win32') {
      await copyFile(bundledPath, targetPath);
    } else {
      await symlink(bundledPath, targetPath);
    }

    return this.getStatus();
  }
}
