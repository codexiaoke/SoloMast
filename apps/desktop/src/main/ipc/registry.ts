import type { DesktopChannel } from '@solomast/desktop-bridge';
import { ipcMain } from 'electron';
import type { z } from 'zod';

import { assertTrustedSender } from '../app/security-guards';

/**
 * Single registration gateway enforced for every Electron IPC channel: verifies
 * sender frame trust, validates payloads at runtime with Zod, and returns safe
 * error messages without leaking internal stack traces.
 */
export function registerVerifiedIpc<TOutput, TResult>(
  channel: DesktopChannel,
  schema: z.ZodType<TOutput, z.ZodTypeDef, unknown>,
  handler: (input: TOutput) => Promise<TResult>,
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
