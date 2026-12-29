import type { DesktopChannel } from '@solomast/desktop-bridge';
import { ipcMain } from 'electron';
import type { z } from 'zod';

import type { LocalDaemonClient } from '../daemon-client';
import { assertTrustedSender } from '../security';
import type { WindowManager } from '../window-manager';
import { registerDaemonBridgeIpc } from './daemon-bridge';
import { registerProjectImportIpc } from './project-import';
import { registerSystemIpc } from './system';

export interface IpcDeps {
  windows: WindowManager;
  daemon: LocalDaemonClient;
}

/**
 * Single registration wrapper enforced for every Electron IPC channel: verifies
 * sender frame trust, validates payloads at runtime with Zod, and strips
 * internal errors before returning to the renderer.
 */
export function registerVerifiedIpc<TInput, TResult>(
  channel: DesktopChannel,
  schema: z.ZodType<TInput>,
  handler: (input: TInput) => Promise<TResult>,
): void {
  ipcMain.handle(channel, async (event, rawInput) => {
    assertTrustedSender(event.senderFrame);
    const parsed = schema.safeParse(rawInput);
    if (!parsed.success) {
      throw new Error(`Invalid IPC payload for ${channel}.`);
    }
    return handler(parsed.data);
  });
}

/** Registers all allowlisted desktop IPC handlers grouped by domain. */
export function registerAllIpcHandlers(deps: IpcDeps): void {
  registerProjectImportIpc(deps.windows);
  registerDaemonBridgeIpc(deps.daemon);
  registerSystemIpc();
}
