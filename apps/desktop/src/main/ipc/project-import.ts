import {
  DESKTOP_CHANNELS,
  EmptyInputSchema,
  type PickDirectoryResult,
} from '@solomast/desktop-bridge';
import { dialog } from 'electron';

import type { WindowManager } from '../window-manager';
import { registerVerifiedIpc } from './index';

/** Registers local project directory selection IPC (user-consented paths only). */
export function registerProjectImportIpc(windows: WindowManager): void {
  registerVerifiedIpc(
    DESKTOP_CHANNELS.pickProjectDirectory,
    EmptyInputSchema,
    async (): Promise<PickDirectoryResult> => {
      const parent = windows.getWindow();
      const options = {
        properties: ['openDirectory' as const],
        title: 'Select Project Folder',
      };
      const res = parent
        ? await dialog.showOpenDialog(parent, options)
        : await dialog.showOpenDialog(options);

      return {
        canceled: res.canceled,
        directoryPath: res.canceled ? null : (res.filePaths[0] ?? null),
      };
    },
  );
}
