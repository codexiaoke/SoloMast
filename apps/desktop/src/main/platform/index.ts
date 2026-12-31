import { DarwinPlatformAdapter } from './darwin';
import { LinuxPlatformAdapter } from './linux';
import type { PlatformAdapter } from './types';
import { Win32PlatformAdapter } from './win32';

/** Instantiates the host-specific PlatformAdapter for the running operating system. */
export function createPlatformAdapter(): PlatformAdapter {
  switch (process.platform) {
    case 'darwin':
      return new DarwinPlatformAdapter();
    case 'win32':
      return new Win32PlatformAdapter();
    default:
      return new LinuxPlatformAdapter();
  }
}

export type { PlatformAdapter } from './types';
