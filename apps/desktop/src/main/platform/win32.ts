import { execFile } from 'node:child_process';
import { homedir } from 'node:os';
import { join } from 'node:path';
import { promisify } from 'node:util';
import type { LocalOpener } from '@solomast/desktop-bridge';

import type { PlatformAdapter } from './types';

const execFileAsync = promisify(execFile);

async function whereExists(command: string): Promise<boolean> {
  try {
    await execFileAsync('where', [command]);
    return true;
  } catch {
    return false;
  }
}

/** Windows platform adapter (%APPDATA%\\SoloMast, Named Pipe, Explorer/WT). */
export class Win32PlatformAdapter implements PlatformAdapter {
  readonly id = 'win32' as const;

  getConfigDir(): string {
    if (process.env.SOLOMAST_CONFIG_DIR) {
      return process.env.SOLOMAST_CONFIG_DIR;
    }
    const appData = process.env.APPDATA || join(homedir(), 'AppData', 'Roaming');
    return join(appData, 'SoloMast');
  }

  getDaemonSocketPath(): string {
    const user = (process.env.USERNAME || 'user').replace(/[^a-zA-Z0-9._-]/gu, '_');
    return `\\\\.\\pipe\\solomast-device-${user}`;
  }

  getCliInstallDir(): string {
    const localAppData = process.env.LOCALAPPDATA || join(homedir(), 'AppData', 'Local');
    return join(localAppData, 'SoloMast', 'bin');
  }

  getBinaryName(baseName: 'solomast' | 'solomast-device'): string {
    return `${baseName}.exe`;
  }

  async detectOpeners(): Promise<LocalOpener[]> {
    const [wt, vscode, cursor, zed] = await Promise.all([
      whereExists('wt.exe'),
      whereExists('code.cmd'),
      whereExists('cursor.cmd'),
      whereExists('zed.exe'),
    ]);
    return [
      { id: 'file_manager', label: 'Explorer', available: true },
      { id: 'terminal', label: wt ? 'Windows Terminal' : 'Command Prompt', available: true },
      { id: 'vscode', label: 'VS Code', available: vscode },
      { id: 'cursor', label: 'Cursor', available: cursor },
      { id: 'zed', label: 'Zed', available: zed },
    ];
  }

  async openDirectoryInTool(directoryPath: string, openerId: LocalOpener['id']): Promise<boolean> {
    switch (openerId) {
      case 'file_manager':
        await execFileAsync('explorer.exe', [directoryPath]);
        return true;
      case 'terminal':
        if (await whereExists('wt.exe')) {
          await execFileAsync('wt.exe', ['-d', directoryPath]);
          return true;
        }
        await execFileAsync('cmd.exe', [
          '/c',
          'start',
          'cmd.exe',
          '/K',
          `cd /d "${directoryPath}"`,
        ]);
        return true;
      case 'vscode':
        await execFileAsync('code.cmd', [directoryPath]);
        return true;
      case 'cursor':
        await execFileAsync('cursor.cmd', [directoryPath]);
        return true;
      case 'zed':
        await execFileAsync('zed.exe', [directoryPath]);
        return true;
    }
  }

  async configureDaemonAutostart(binaryPath: string, enabled: boolean): Promise<void> {
    const key = 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Run';
    if (!enabled) {
      await execFileAsync('reg.exe', ['delete', key, '/v', 'SoloMastDevice', '/f']).catch(() => {});
      return;
    }
    await execFileAsync('reg.exe', [
      'add',
      key,
      '/v',
      'SoloMastDevice',
      '/t',
      'REG_SZ',
      '/d',
      `"${binaryPath}"`,
      '/f',
    ]);
  }
}
