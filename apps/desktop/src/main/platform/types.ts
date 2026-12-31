import type { LocalOpener } from '@solomast/desktop-bridge';

/**
 * OS abstraction layer isolating macOS, Windows, and Linux differences behind
 * a single contract so higher desktop modules remain platform-agnostic.
 */
export interface PlatformAdapter {
  readonly id: 'darwin' | 'win32' | 'linux';
  /** Returns the shared SoloMast configuration directory used by desktop, CLI, and device. */
  getConfigDir(): string;
  /** Returns the local control socket or named pipe path for solomast-device. */
  getDaemonSocketPath(): string;
  /** Returns candidate installation directory for the user-accessible solomast CLI shim. */
  getCliInstallDir(): string;
  /** Returns the executable filename for a bundled Go binary on this platform. */
  getBinaryName(baseName: 'solomast' | 'solomast-device'): string;
  /** Detects allowlisted local editors and terminals installed on this host. */
  detectOpeners(): Promise<LocalOpener[]>;
  /** Opens a user-bound directory in an allowlisted local tool. */
  openDirectoryInTool(directoryPath: string, openerId: LocalOpener['id']): Promise<boolean>;
  /** Installs or removes user-level background autostart for solomast-device. */
  configureDaemonAutostart(binaryPath: string, enabled: boolean): Promise<void>;
}
