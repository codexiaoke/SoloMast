import { execFile } from 'node:child_process';
import { constants as fsConstants } from 'node:fs';
import { access, mkdir, rm, writeFile } from 'node:fs/promises';
import { homedir } from 'node:os';
import { join } from 'node:path';
import { promisify } from 'node:util';
import type { LocalOpener } from '@solomast/desktop-bridge';

import type { PlatformAdapter } from './types';

const execFileAsync = promisify(execFile);

const LAUNCH_AGENT_LABEL = 'dev.solomast.device';

async function exists(targetPath: string): Promise<boolean> {
  try {
    await access(targetPath, fsConstants.F_OK);
    return true;
  } catch {
    return false;
  }
}

async function hasMacApp(appName: string): Promise<boolean> {
  const candidates = [
    join('/Applications', `${appName}.app`),
    join(homedir(), 'Applications', `${appName}.app`),
  ];
  for (const candidate of candidates) {
    if (await exists(candidate)) {
      return true;
    }
  }
  return false;
}

/** macOS platform adapter (LaunchAgent, ~/.config/solomast, Unix socket, Finder/Terminal). */
export class DarwinPlatformAdapter implements PlatformAdapter {
  readonly id = 'darwin' as const;

  getConfigDir(): string {
    // Use ~/.config/solomast so desktop and Go CLI resolve the exact same path on macOS.
    return process.env.SOLOMAST_CONFIG_DIR || join(homedir(), '.config', 'solomast');
  }

  getDaemonSocketPath(): string {
    return join(this.getConfigDir(), 'device.sock');
  }

  getCliInstallDir(): string {
    return join(homedir(), '.local', 'bin');
  }

  getBinaryName(baseName: 'solomast' | 'solomast-device'): string {
    return baseName;
  }

  async detectOpeners(): Promise<LocalOpener[]> {
    const [vscode, cursor, zed] = await Promise.all([
      hasMacApp('Visual Studio Code'),
      hasMacApp('Cursor'),
      hasMacApp('Zed'),
    ]);
    return [
      { id: 'file_manager', label: 'Finder', available: true },
      { id: 'terminal', label: 'Terminal', available: true },
      { id: 'vscode', label: 'VS Code', available: vscode },
      { id: 'cursor', label: 'Cursor', available: cursor },
      { id: 'zed', label: 'Zed', available: zed },
    ];
  }

  async openDirectoryInTool(directoryPath: string, openerId: LocalOpener['id']): Promise<boolean> {
    switch (openerId) {
      case 'file_manager':
        await execFileAsync('open', [directoryPath]);
        return true;
      case 'terminal':
        await execFileAsync('open', ['-a', 'Terminal', directoryPath]);
        return true;
      case 'vscode':
        await execFileAsync('open', ['-a', 'Visual Studio Code', directoryPath]);
        return true;
      case 'cursor':
        await execFileAsync('open', ['-a', 'Cursor', directoryPath]);
        return true;
      case 'zed':
        await execFileAsync('open', ['-a', 'Zed', directoryPath]);
        return true;
    }
  }

  async configureDaemonAutostart(binaryPath: string, enabled: boolean): Promise<void> {
    const agentsDir = join(homedir(), 'Library', 'LaunchAgents');
    const plistPath = join(agentsDir, `${LAUNCH_AGENT_LABEL}.plist`);
    if (!enabled) {
      await rm(plistPath, { force: true });
      return;
    }

    await mkdir(agentsDir, { recursive: true, mode: 0o700 });
    const xml = [
      '<?xml version="1.0" encoding="UTF-8"?>',
      '<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">',
      '<plist version="1.0">',
      '<dict>',
      `  <key>Label</key><string>${LAUNCH_AGENT_LABEL}</string>`,
      '  <key>ProgramArguments</key>',
      '  <array>',
      `    <string>${binaryPath}</string>`,
      '  </array>',
      '  <key>RunAtLoad</key><true/>',
      '  <key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>',
      '</dict>',
      '</plist>',
      '',
    ].join('\n');
    await writeFile(plistPath, xml, { encoding: 'utf8', mode: 0o600 });
  }
}
