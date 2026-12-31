import { existsSync } from 'node:fs';
import { join } from 'node:path';
import type { DaemonStatus } from '@solomast/desktop-bridge';
import { app, dialog, Menu, type MenuItemConstructorOptions, nativeImage, Tray } from 'electron';

import type { LocalDaemonService } from '../modules/daemon/service';
import type { WindowManager } from './window-manager';

const ROLE_LABELS: Record<DaemonStatus['hostRole'], string> = {
  client_only: '纯客户端',
  dev_channel: '开发机通道',
  edge_node: '边缘设备',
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
    const icon = resolveTrayIcon();
    this.tray = new Tray(icon);
    this.tray.setToolTip('SoloMast');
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
    const roleLabel = status ? ROLE_LABELS[status.hostRole] : '纯客户端';
    const daemonLabel = status?.connected ? '后台服务在线' : '后台服务待命';

    const items: MenuItemConstructorOptions[] = [
      {
        label: '打开 SoloMast',
        click: () => {
          void this.windows.createOrFocusMainWindow();
        },
      },
      { type: 'separator' },
      { label: `本机模式：${roleLabel}（${daemonLabel}）`, enabled: false },
    ];

    if (status && status.shares.length > 0) {
      items.push({
        label: `运行中的本机连接（${status.shares.length}）`,
        submenu: status.shares.map((share) => ({
          label: `停止 ${share.label}（${share.localTarget}）`,
          click: () => {
            void this.daemon.stopLocalShare(share.id).then(() => this.refresh());
          },
        })),
      });
    } else {
      items.push({ label: '运行中的本机连接：无', enabled: false });
    }

    if (status && status.hostRole !== 'client_only') {
      items.push(
        { type: 'separator' },
        {
          label: status.remotePaused ? '恢复远程管理' : '暂停远程管理',
          click: () => {
            void this.daemon.setRemotePaused(!status.remotePaused).then(() => this.refresh());
          },
        },
        {
          label: '紧急解绑本机',
          click: () => {
            void this.daemon
              .emergencyUnbind()
              .then(() => this.refresh())
              .catch(() => {
                dialog.showErrorBox(
                  '未能确认紧急解绑',
                  '请检查本机后台，确认连接已断开、设备身份和网络授权已移除。',
                );
              });
          },
        },
      );
    }

    items.push(
      { type: 'separator' },
      {
        label: '退出 SoloMast 桌面端',
        click: () => {
          void this.onRequestQuit();
        },
      },
    );

    this.tray.setContextMenu(Menu.buildFromTemplate(items));
  }
}

/** Resolves the monochrome Aero Sail tray icon from packaged or dev resources. */
function resolveTrayIcon(): Electron.NativeImage {
  const candidates = [
    join(process.resourcesPath || '', 'icons', 'trayTemplate.png'),
    join(app.getAppPath(), 'resources', 'icons', 'trayTemplate.png'),
  ];
  for (const candidate of candidates) {
    if (existsSync(candidate)) {
      const image = nativeImage.createFromPath(candidate);
      if (!image.isEmpty()) {
        if (process.platform === 'darwin') {
          image.setTemplateImage(true);
        }
        return image;
      }
    }
  }
  return nativeImage.createEmpty();
}
