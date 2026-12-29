import { app, Menu, nativeImage, Tray } from 'electron';

import type { WindowManager } from './window-manager';

/** Manages the optional system tray indicator and quick desktop actions. */
export class TrayManager {
  private tray: Tray | null = null;

  constructor(private readonly windows: WindowManager) {}

  init(): void {
    // Use an empty template icon in M0 until branded tray assets land in M2.
    const icon = nativeImage.createEmpty();
    this.tray = new Tray(icon);
    this.tray.setToolTip('SoloMast');

    const menu = Menu.buildFromTemplate([
      {
        label: 'Open SoloMast',
        click: () => {
          this.windows.createMainWindow();
        },
      },
      { type: 'separator' },
      {
        label: 'Quit SoloMast Desktop',
        click: () => {
          this.windows.markQuitting();
          app.quit();
        },
      },
    ]);
    this.tray.setContextMenu(menu);
  }

  destroy(): void {
    this.tray?.destroy();
    this.tray = null;
  }
}
