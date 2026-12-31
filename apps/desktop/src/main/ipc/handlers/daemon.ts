import {
  CheckTunnelInputSchema,
  ConnectNetworkInputSchema,
  CreateLocalPreviewInputSchema,
  DESKTOP_CHANNELS,
  EmptyInputSchema,
  NetworkInvitationInputSchema,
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

  registerVerifiedIpc(DESKTOP_CHANNELS.requestNetwork, EmptyInputSchema, () =>
    daemon.requestNetwork(),
  );
  registerVerifiedIpc(DESKTOP_CHANNELS.inspectNetwork, NetworkInvitationInputSchema, (input) =>
    daemon.reviewNetwork('inspect', input),
  );
  registerVerifiedIpc(DESKTOP_CHANNELS.joinNetwork, NetworkInvitationInputSchema, (input) =>
    daemon.reviewNetwork('join', input),
  );
  registerVerifiedIpc(DESKTOP_CHANNELS.listNetworks, EmptyInputSchema, () => daemon.listNetworks());
  registerVerifiedIpc(DESKTOP_CHANNELS.checkTunnel, CheckTunnelInputSchema, (input) =>
    daemon.checkTunnel(input),
  );
  registerVerifiedIpc(DESKTOP_CHANNELS.connectNetwork, ConnectNetworkInputSchema, (input) =>
    daemon.connectNetwork(input),
  );

  registerVerifiedIpc(
    DESKTOP_CHANNELS.createLocalPreview,
    CreateLocalPreviewInputSchema,
    async (input) => {
      const share = await daemon.createLocalPreview(input);
      notifier.show(
        input.publish ? '已发布 HTTPS 预览' : '已登记本机预览',
        input.publish
          ? '访客需使用预设访问码。可以从托盘停止发布。'
          : `${share.label}（${share.localTarget}）仅保存在本机，可随时从托盘移除。`,
        '/infrastructure?tab=frp',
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
