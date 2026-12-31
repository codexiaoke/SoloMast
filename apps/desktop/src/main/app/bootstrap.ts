import { existsSync } from 'node:fs';
import { join } from 'node:path';
import { app, BrowserWindow, nativeImage } from 'electron';

import { SecureClipboard } from '../core/clipboard';
import { SharedConfigStore } from '../core/config-store';
import { DesktopLogger } from '../core/logger';
import { DesktopNotifier } from '../core/notifications';
import { DesktopSecretStore } from '../core/secret-store';
import { registerAllIpcHandlers } from '../ipc';
import { AgentAdapterRegistry } from '../modules/agents/registry';
import { AgentSkillManager } from '../modules/agents/skills';
import { CliInstallerService } from '../modules/cli/installer';
import { LocalDaemonService } from '../modules/daemon/service';
import { DesktopUpdateChecker } from '../modules/updater/checker';
import { ProjectBindingManager } from '../modules/workspace/bindings';
import { WorkspaceOpenerService } from '../modules/workspace/openers';
import { PanelLocalProxy } from '../network/panel-proxy';
import { createPlatformAdapter } from '../platform';
import { installAppMenu } from './menu';
import { extractDeepLinkFromArgv, registerProtocolHandler } from './protocol';
import { TrayManager } from './tray-manager';
import { WindowManager } from './window-manager';

/**
 * Explicit dependency wiring and lifecycle orchestration for the SoloMast
 * desktop shell. Keeps main/index.ts thin while preventing hidden globals.
 */
export function bootstrapDesktopApp(): void {
  const gotLock = app.requestSingleInstanceLock();
  if (!gotLock) {
    app.quit();
    return;
  }

  const platform = createPlatformAdapter();
  const configStore = new SharedConfigStore(platform.getConfigDir());
  const logger = new DesktopLogger(platform.getConfigDir());
  const secretStore = new DesktopSecretStore(platform.getConfigDir());
  const clipboard = new SecureClipboard();
  const panelProxy = new PanelLocalProxy(logger, secretStore);
  const daemon = new LocalDaemonService(platform, configStore, logger, app.getAppPath());
  const windows = new WindowManager(daemon, configStore);
  const agents = new AgentAdapterRegistry();
  const skills = new AgentSkillManager();
  const bindings = new ProjectBindingManager(configStore);
  const openers = new WorkspaceOpenerService(platform, bindings);
  const cliInstaller = new CliInstallerService(platform);
  const updater = new DesktopUpdateChecker(configStore);

  const activateRoute = (route?: string) => {
    void windows.createOrFocusMainWindow().then(() => {
      if (route) {
        windows.emitNavigateRoute(route);
      }
    });
  };
  const notifier = new DesktopNotifier(activateRoute);

  let quitInProgress = false;
  const requestGracefulQuit = async (): Promise<void> => {
    if (quitInProgress) {
      return;
    }
    quitInProgress = true;
    try {
      const action = await windows.confirmQuitAction();
      if (action === 'cancel') {
        quitInProgress = false;
        return;
      }
      if (action === 'stop_and_quit') {
        const status = await daemon.getStatus();
        for (const share of status.shares) {
          await daemon.stopLocalShare(share.id).catch(() => {});
        }
      }
      windows.markQuitting();
      app.quit();
    } catch {
      quitInProgress = false;
    }
  };

  const tray = new TrayManager(windows, daemon, requestGracefulQuit);

  daemon.onStatusChanged((status) => {
    tray.updateStatus(status);
    windows.emitDaemonStatus(status);
  });

  registerProtocolHandler((route) => {
    activateRoute(route);
  });

  app.on('second-instance', (_event, argv) => {
    const deepRoute = extractDeepLinkFromArgv(argv);
    activateRoute(deepRoute ?? undefined);
  });

  process.on('uncaughtException', (error) => {
    logger.error('process', 'Uncaught exception in desktop main process', {
      error: error.message,
    });
  });

  process.on('unhandledRejection', (reason) => {
    logger.error('process', 'Unhandled promise rejection in desktop main process', {
      reason: reason instanceof Error ? reason.message : String(reason),
    });
  });

  void app.whenReady().then(async () => {
    await panelProxy.start();

    const stored = await configStore.readConnection();
    if (stored.panelUrl) {
      const host = new URL(stored.panelUrl).host;
      await panelProxy.setUpstream({
        panelUrl: stored.panelUrl,
        trustedFingerprint256: stored.trustedFingerprints[host],
      });
    }

    // Auto-sync official SoloMast bootstrap skill & CLI on launch so Codex / Claude Code / Gemini
    // recognize SoloMast immediately after installing the client (ego-lite zero-friction pattern).
    void skills.syncAll().catch((err) => {
      logger.warn('skills', 'Failed to auto-sync SoloMast bootstrap skill on startup', {
        error: err instanceof Error ? err.message : String(err),
      });
    });
    void cliInstaller.getStatus().then((cliState) => {
      if (cliState.bundledAvailable && !cliState.installedInPath) {
        return cliInstaller.install().catch(() => {});
      }
      return undefined;
    });

    registerAllIpcHandlers({
      platform,
      configStore,
      logger,
      clipboard,
      notifier,
      panelProxy,
      windows,
      daemon,
      agents,
      skills,
      bindings,
      openers,
      cliInstaller,
      updater,
    });

    if (process.platform === 'darwin' && app.dock) {
      const dockIconCandidates = [
        join(process.resourcesPath || '', 'icons', 'icon.png'),
        join(app.getAppPath(), 'resources', 'icons', 'icon.png'),
      ];
      for (const candidate of dockIconCandidates) {
        if (existsSync(candidate)) {
          const dockImage = nativeImage.createFromPath(candidate);
          if (!dockImage.isEmpty()) {
            app.dock.setIcon(dockImage);
          }
          break;
        }
      }
    }

    installAppMenu(requestGracefulQuit);
    tray.init();
    await windows.createOrFocusMainWindow();

    app.on('activate', () => {
      if (BrowserWindow.getAllWindows().length === 0) {
        void windows.createOrFocusMainWindow();
      } else {
        void windows.createOrFocusMainWindow();
      }
    });
  });

  app.on('before-quit', () => {
    windows.markQuitting();
    clipboard.dispose();
    tray.destroy();
    void panelProxy.stop();
  });

  app.on('window-all-closed', () => {
    if (process.platform !== 'darwin') {
      app.quit();
    }
  });
}
