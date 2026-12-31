import { execFile } from 'node:child_process';
import { constants as fsConstants } from 'node:fs';
import { access, mkdir, rm, writeFile } from 'node:fs/promises';
import { homedir } from 'node:os';
import { join } from 'node:path';
import { promisify } from 'node:util';
import type { LocalOpener } from '@solomast/desktop-bridge';

import type { PlatformAdapter } from './types';

const execFileAsync = promisify(execFile);

async function commandExists(command: string): Promise<boolean> {
  try {
    await execFileAsync('which', [command]);
    return true;
  } catch {
    return false;
  }
}

async function exists(targetPath: string): Promise<boolean> {
  try {
    await access(targetPath, fsConstants.F_OK);
    return true;
  } catch {
    return false;
  }
}

/** Linux platform adapter (XDG config dir, Unix socket, systemd --user, xdg-open). */
export class LinuxPlatformAdapter implements PlatformAdapter {
  readonly id = 'linux' as const;

  getConfigDir(): string {
    if (process.env.SOLOMAST_CONFIG_DIR) {
      return process.env.SOLOMAST_CONFIG_DIR;
    }
    const xdgConfig = process.env.XDG_CONFIG_HOME || join(homedir(), '.config');
    return join(xdgConfig, 'solomast');
  }

  getDaemonSocketPath(): string {
    const runtimeDir = process.env.XDG_RUNTIME_DIR;
    if (runtimeDir) {
      return join(runtimeDir, 'solomast-device.sock');
    }
    return join(this.getConfigDir(), 'device.sock');
  }

  getCliInstallDir(): string {
    return join(homedir(), '.local', 'bin');
  }

  getBinaryName(baseName: 'solomast' | 'solomast-device'): string {
    return baseName;
  }

  async detectOpeners(): Promise<LocalOpener[]> {
    const [xdgOpen, term, vscode, cursor, zed] = await Promise.all([
      commandExists('xdg-open'),
      Promise.any([
        commandExists('x-terminal-emulator'),
        commandExists('gnome-terminal'),
        commandExists('konsole'),
      ]).catch(() => false),
      commandExists('code'),
      commandExists('cursor'),
      commandExists('zed'),
    ]);
    return [
      { id: 'file_manager', label: 'File Manager', available: xdgOpen },
      { id: 'terminal', label: 'Terminal', available: Boolean(term) },
      { id: 'vscode', label: 'VS Code', available: vscode },
      { id: 'cursor', label: 'Cursor', available: cursor },
      { id: 'zed', label: 'Zed', available: zed },
    ];
  }

  async openDirectoryInTool(directoryPath: string, openerId: LocalOpener['id']): Promise<boolean> {
    switch (openerId) {
      case 'file_manager':
        await execFileAsync('xdg-open', [directoryPath]);
        return true;
      case 'terminal':
        if (await commandExists('x-terminal-emulator')) {
          await execFileAsync('x-terminal-emulator', ['--working-directory', directoryPath]);
          return true;
        }
        if (await commandExists('gnome-terminal')) {
          await execFileAsync('gnome-terminal', ['--working-directory', directoryPath]);
          return true;
        }
        return false;
      case 'vscode':
        await execFileAsync('code', [directoryPath]);
        return true;
      case 'cursor':
        await execFileAsync('cursor', [directoryPath]);
        return true;
      case 'zed':
        await execFileAsync('zed', [directoryPath]);
        return true;
    }
  }

  async configureDaemonAutostart(binaryPath: string, enabled: boolean): Promise<void> {
    const systemdDir = join(homedir(), '.config', 'systemd', 'user');
    const unitPath = join(systemdDir, 'solomast-device.service');
    if (!enabled) {
      await rm(unitPath, { force: true });
      return;
    }

    await mkdir(systemdDir, { recursive: true, mode: 0o700 });
    const unit = [
      '[Unit]',
      'Description=SoloMast User Device Service',
      'After=network-online.target',
      '',
      '[Service]',
      `ExecStart=${binaryPath}`,
      'Restart=on-failure',
      'RestartSec=5',
      '',
      '[Install]',
      'WantedBy=default.target',
      '',
    ].join('\n');
    await writeFile(unitPath, unit, { encoding: 'utf8', mode: 0o600 });
    if (await exists(unitPath)) {
      await execFileAsync('systemctl', ['--user', 'daemon-reload']).catch(() => {});
    }
  }
}
