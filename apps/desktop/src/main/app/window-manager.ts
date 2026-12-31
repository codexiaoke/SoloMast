import { existsSync } from 'node:fs';
import { join } from 'node:path';
import { type DaemonStatus, DESKTOP_EVENTS } from '@solomast/desktop-bridge';
import { app, BrowserWindow, dialog, nativeTheme } from 'electron';

import type { SharedConfigStore } from '../core/config-store';
import type { LocalDaemonService } from '../modules/daemon/service';
import { hardenWebContents } from './security-guards';

/**
 * Manages the primary Electron workbench window lifecycle, persisted window bounds,
 * close-to-tray behavior, quit guards for active background shares, and push events.
 */
export class WindowManager {
  private mainWindow: BrowserWindow | null = null;
  private isQuitting = false;
  private boundsSaveTimer: ReturnType<typeof setTimeout> | null = null;

  constructor(
    private readonly daemon: LocalDaemonService,
    private readonly configStore: SharedConfigStore,
  ) {}

  markQuitting(): void {
    this.isQuitting = true;
  }

  getWindow(): BrowserWindow | null {
    return this.mainWindow;
  }

  async createOrFocusMainWindow(): Promise<BrowserWindow> {
    if (this.mainWindow && !this.mainWindow.isDestroyed()) {
      if (this.mainWindow.isMinimized()) {
        this.mainWindow.restore();
      }
      this.mainWindow.show();
      this.mainWindow.focus();
      return this.mainWindow;
    }

    const stored = await this.configStore.readConnection();
    const bounds = stored.windowBounds;

    const iconCandidates = [
      join(process.resourcesPath || '', 'icons', 'icon.png'),
      join(app.getAppPath(), 'resources', 'icons', 'icon.png'),
    ];
    const windowIcon = iconCandidates.find((candidate) => existsSync(candidate));

    const win = new BrowserWindow({
      width: bounds?.width ?? 1320,
      height: bounds?.height ?? 860,
      x: bounds?.x,
      y: bounds?.y,
      minWidth: 920,
      minHeight: 620,
      show: false,
      icon: windowIcon,
      backgroundColor: nativeTheme.shouldUseDarkColors ? '#0f1117' : '#f7f8fa',
      title: 'SoloMast',
      titleBarStyle: process.platform === 'darwin' ? 'hiddenInset' : 'hidden',
      ...(process.platform === 'darwin'
        ? { trafficLightPosition: { x: 16, y: 15 } }
        : {
            titleBarOverlay: {
              color: '#00000000',
              symbolColor: '#8b93a7',
              height: 44,
            },
          }),
      webPreferences: {
        preload: join(__dirname, '../preload/index.cjs'),
        contextIsolation: true,
        sandbox: true,
        nodeIntegration: false,
        webSecurity: true,
      },
    });

    // Wait for first painted frame so the window never flashes white/black on startup.
    win.once('ready-to-show', () => {
      if (!win.isDestroyed()) {
        win.show();
      }
    });

    hardenWebContents(win.webContents);

    const scheduleSaveBounds = () => {
      if (this.boundsSaveTimer) {
        clearTimeout(this.boundsSaveTimer);
      }
      this.boundsSaveTimer = setTimeout(() => {
        if (!win.isDestroyed() && !win.isMinimized() && !win.isMaximized()) {
          const nextBounds = win.getBounds();
          void this.configStore.updateConnection((current) => ({
            ...current,
            windowBounds: nextBounds,
          }));
        }
      }, 400);
    };

    win.on('resize', scheduleSaveBounds);
    win.on('move', scheduleSaveBounds);

    win.on('show', () => this.emitVisibility(true));
    win.on('focus', () => this.emitVisibility(true));
    win.on('hide', () => this.emitVisibility(false));
    win.on('minimize', () => this.emitVisibility(false));

    win.on('close', (event) => {
      if (this.isQuitting) {
        return;
      }
      // Keep the window alive in the system tray when clicking the window close button.
      event.preventDefault();
      win.hide();
      this.emitVisibility(false);
    });

    win.on('closed', () => {
      this.mainWindow = null;
    });

    const devUrl = process.env.ELECTRON_RENDERER_URL;
    if (devUrl) {
      void win.loadURL(devUrl);
    } else {
      void win.loadFile(join(__dirname, '../renderer/index.html'));
    }

    this.mainWindow = win;
    return win;
  }

  /** Prompts the user before quitting whenever the Go daemon holds active shares. */
  async confirmQuitAction(): Promise<'keep_and_quit' | 'stop_and_quit' | 'cancel'> {
    const status = await this.daemon.getStatus();
    if (status.activeShares === 0) {
      return 'keep_and_quit';
    }

    const win = this.mainWindow;
    const options = {
      type: 'info' as const,
      buttons: ['保持后台连接并退出', '停止本机连接并退出', '取消'],
      defaultId: 0,
      cancelId: 2,
      title: '存在运行中的本机连接',
      message: `当前有 ${status.activeShares} 个本地隧道或临时预览正在由后台服务（solomast-device）维持运行。`,
      detail: '你可以只退出桌面窗口并保持后台连接不断开，或先停止所有本机连接再退出。',
    };

    const result = win
      ? await dialog.showMessageBox(win, options)
      : await dialog.showMessageBox(options);

    if (result.response === 0) {
      return 'keep_and_quit';
    }
    if (result.response === 1) {
      return 'stop_and_quit';
    }
    return 'cancel';
  }

  emitNavigateRoute(route: string): void {
    const win = this.mainWindow;
    if (win && !win.isDestroyed()) {
      win.webContents.send(DESKTOP_EVENTS.navigateRoute, route);
    }
  }

  emitDaemonStatus(status: DaemonStatus): void {
    const win = this.mainWindow;
    if (win && !win.isDestroyed()) {
      win.webContents.send(DESKTOP_EVENTS.daemonStatusChanged, status);
    }
  }

  private emitVisibility(visible: boolean): void {
    const win = this.mainWindow;
    if (win && !win.isDestroyed()) {
      win.webContents.send(DESKTOP_EVENTS.windowVisibility, visible);
    }
  }
}
