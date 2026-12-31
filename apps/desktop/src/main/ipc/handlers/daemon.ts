import {
  CreateLocalPreviewInputSchema,
  DESKTOP_CHANNELS,
  EmptyInputSchema,
  SetHostRoleInputSchema,
  SetRemotePausedInputSchema,
  StopLocalShareInputSchema,
} from '@solomast/desktop-bridge';

import type { DesktopNotifier } from '../../core/notifications';
import type { LocalDaemonService } from '../../modules/daemon/service';
import { registerVerifiedIpc } from '../registry';

export interface DaemonHandlerDeps {
  daemon: LocalDaemonService;
  notifier: DesktopNotifier;
}

/** Registers IPC handlers for Go solomast-device status, host role, previews, and emergency controls. */
export function registerDaemonHandlers({ daemon, notifier }: DaemonHandlerDeps): void {
  registerVerifiedIpc(DESKTOP_CHANNELS.getDaemonStatus, EmptyInputSchema, async () =>
    daemon.getStatus(),
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.setHostRole, SetHostRoleInputSchema, async (input) =>
    daemon.setHostRole(input),
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.setRemotePaused, SetRemotePausedInputSchema, async (input) =>
    daemon.setRemotePaused(input.paused),
  );

  registerVerifiedIpc(
    DESKTOP_CHANNELS.createLocalPreview,
    CreateLocalPreviewInputSchema,
    async (input) => {
      const share = await daemon.createLocalPreview(input);
      notifier.show(
        'Local Preview Started',
        `${share.label} (${share.localTarget}) is active. Stop anytime from the tray.`,
        '/devices',
      );
      return share;
    },
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.stopLocalPreview, StopLocalShareInputSchema, async (input) =>
    daemon.stopLocalShare(input.shareId),
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.stopLocalShare, StopLocalShareInputSchema, async (input) =>
    daemon.stopLocalShare(input.shareId),
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.emergencyUnbind, EmptyInputSchema, async () =>
    daemon.emergencyUnbind(),
  );
}
