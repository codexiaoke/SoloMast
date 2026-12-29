import {
  DESKTOP_CHANNELS,
  EmptyInputSchema,
  StopLocalShareInputSchema,
} from '@solomast/desktop-bridge';

import type { LocalDaemonClient } from '../daemon-client';
import { registerVerifiedIpc } from './index';

/** Registers IPC handlers proxying status and stop actions to the Go device daemon. */
export function registerDaemonBridgeIpc(daemon: LocalDaemonClient): void {
  registerVerifiedIpc(DESKTOP_CHANNELS.getDaemonStatus, EmptyInputSchema, async () =>
    daemon.getStatus(),
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.stopLocalShare, StopLocalShareInputSchema, async (input) =>
    daemon.stopLocalShare(input.shareId),
  );
}
