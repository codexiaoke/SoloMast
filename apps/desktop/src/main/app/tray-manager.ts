import type { DaemonStatus } from '@solomast/desktop-bridge';
import { Menu, type MenuItemConstructorOptions, nativeImage, Tray } from 'electron';

import type { LocalDaemonService } from '../modules/daemon/service';
import type { WindowManager } from './window-manager';

const ROLE_LABELS: Record<DaemonStatus['hostRole'], string> = {
  client_only: 'Client Only',
  dev_channel: 'Dev Channel',
  edge_node: 'Edge Node',
};

/**
 * Manages the system tray icon and dynamic context menu displaying host identity,
 * active previews/tunnels with one-click stop, and offline emergency controls.
 */
export class TrayManager {
  private tray: Tray | null = null;
  private latestStatus: DaemonStatus | null = null;

  constructor(
    private readonly windows: WindowManager,
    private readonly daemon: LocalDaemonService,
    private readonly onRequestQuit: () => Promise<void>,
  ) {}

  init(): void {
    const icon = nativeImage.createEmpty();
    this.tray = new Tray(icon);
    this.tray.setToolTip('SoloMast');
    if (process.platform === 'darwin') {
      this.tray.setTitle('SM');
    }
    this.tray.on('double-click', () => {
      void this.windows.createOrFocusMainWindow();
    });
    this.rebuildMenu();
    void this.refresh();
  }

  async refresh(): Promise<void> {
    this.latestStatus = await this.daemon.getStatus();
    this.rebuildMenu();
  }

  updateStatus(status: DaemonStatus): void {
    this.latestStatus = status;
    this.rebuildMenu();
  }

  destroy(): void {
    this.tray?.destroy();
    this.tray = null;
  }

  private rebuildMenu(): void {
    if (!this.tray) {
      return;
    }

    const status = this.latestStatus;
    const roleLabel = status ? ROLE_LABELS[status.hostRole] : 'Client Only';
    const daemonLabel = status?.connected ? 'Daemon Online' : 'Daemon Standby';

    const items: MenuItemConstructorOptions[] = [
      {
        label: 'Open SoloMast',
        click: () => {
          void this.windows.createOrFocusMainWindow();
        },
      },
      { type: 'separator' },
      { label: `Mode: ${roleLabel} (${daemonLabel})`, enabled: false },
    ];

    if (status && status.shares.length > 0) {
      items.push({
        label: `Active Local Shares (${status.shares.length})`,
        submenu: status.shares.map((share) => ({
          label: `Stop ${share.label} (${share.localTarget})`,
          click: () => {
            void this.daemon.stopLocalShare(share.id).then(() => this.refresh());
          },
        })),
      });
    } else {
      items.push({ label: 'Active Local Shares: None', enabled: false });
    }

    if (status && status.hostRole !== 'client_only') {
      items.push(
        { type: 'separator' },
        {
          label: status.remotePaused ? 'Resume Remote Management' : 'Pause Remote Management',
          click: () => {
            void this.daemon.setRemotePaused(!status.remotePaused).then(() => this.refresh());
          },
        },
        {
          label: 'Emergency Unbind Local Host',
          click: () => {
            void this.daemon.emergencyUnbind().then(() => this.refresh());
          },
        },
      );
    }

    items.push(
      { type: 'separator' },
      {
        label: 'Quit SoloMast Desktop',
        click: () => {
          void this.onRequestQuit();
        },
      },
    );

    this.tray.setContextMenu(Menu.buildFromTemplate(items));
  }
}
