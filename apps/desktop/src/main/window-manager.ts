import { join } from 'node:path';
import { BrowserWindow, dialog } from 'electron';

import type { LocalDaemonClient } from './daemon-client';
import { hardenWebContents } from './security';

/** Manages the primary Electron workbench window lifecycle and quit guards. */
export class WindowManager {
  private mainWindow: BrowserWindow | null = null;
  private isQuitting = false;

  constructor(private readonly daemon: LocalDaemonClient) {}

  markQuitting(): void {
    this.isQuitting = true;
  }

  getWindow(): BrowserWindow | null {
    return this.mainWindow;
  }

  createMainWindow(): BrowserWindow {
    if (this.mainWindow && !this.mainWindow.isDestroyed()) {
      this.mainWindow.focus();
      return this.mainWindow;
    }

    const win = new BrowserWindow({
      width: 1280,
      height: 820,
      minWidth: 900,
      minHeight: 620,
      title: 'SoloMast',
      webPreferences: {
        preload: join(__dirname, '../preload/index.cjs'),
        contextIsolation: true,
        sandbox: true,
        nodeIntegration: false,
        webSecurity: true,
      },
    });

    hardenWebContents(win.webContents);

    win.on('close', (event) => {
      if (this.isQuitting) {
        return;
      }
      event.preventDefault();
      void this.confirmCloseWithActiveShares(win);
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

  private async confirmCloseWithActiveShares(win: BrowserWindow): Promise<void> {
    const status = await this.daemon.getStatus();
    if (status.activeShares === 0) {
      this.isQuitting = true;
      win.close();
      return;
    }

    const choice = await dialog.showMessageBox(win, {
      type: 'info',
      buttons: ['Keep Background Shares & Close', 'Cancel'],
      defaultId: 0,
      cancelId: 1,
      title: 'Active Background Shares',
      message: `${status.activeShares} local background share(s) are managed by the Go device service and will stay active after closing SoloMast Desktop.`,
    });
    if (choice.response === 0) {
      this.isQuitting = true;
      win.close();
    }
  }
}
