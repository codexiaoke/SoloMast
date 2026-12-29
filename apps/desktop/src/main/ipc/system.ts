import {
  DESKTOP_CHANNELS,
  type DesktopAppInfo,
  EmptyInputSchema,
  OpenExternalUrlInputSchema,
} from '@solomast/desktop-bridge';
import { app } from 'electron';

import { openSafeExternalUrl } from '../security';
import { registerVerifiedIpc } from './index';

/** Registers system metadata and allowlisted external link handlers. */
export function registerSystemIpc(): void {
  registerVerifiedIpc(
    DESKTOP_CHANNELS.getAppInfo,
    EmptyInputSchema,
    async (): Promise<DesktopAppInfo> => {
      const platform =
        process.platform === 'darwin' || process.platform === 'win32' ? process.platform : 'linux';
      return {
        version: app.getVersion(),
        platform,
      };
    },
  );

  registerVerifiedIpc(
    DESKTOP_CHANNELS.openExternalUrl,
    OpenExternalUrlInputSchema,
    async (input) => {
      await openSafeExternalUrl(input.url);
    },
  );
}
