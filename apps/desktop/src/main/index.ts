import { app, BrowserWindow } from 'electron';

import { LocalDaemonClient } from './daemon-client';
import { registerAllIpcHandlers } from './ipc';
import { TrayManager } from './tray-manager';
import { WindowManager } from './window-manager';

const gotLock = app.requestSingleInstanceLock();
if (!gotLock) {
  app.quit();
} else {
  const daemon = new LocalDaemonClient();
  const windows = new WindowManager(daemon);
  const tray = new TrayManager(windows);

  app.on('second-instance', () => {
    windows.createMainWindow();
  });

  void app.whenReady().then(() => {
    registerAllIpcHandlers({ windows, daemon });
    tray.init();
    windows.createMainWindow();

    app.on('activate', () => {
      if (BrowserWindow.getAllWindows().length === 0) {
        windows.createMainWindow();
      }
    });
  });

  app.on('before-quit', () => {
    windows.markQuitting();
    tray.destroy();
  });

  app.on('window-all-closed', () => {
    if (process.platform !== 'darwin') {
      app.quit();
    }
  });
}
