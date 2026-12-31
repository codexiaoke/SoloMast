import { writeFile } from 'node:fs/promises';
import {
  CopySecretInputSchema,
  DESKTOP_CHANNELS,
  type DesktopAppInfo,
  EmptyInputSchema,
  OpenExternalUrlInputSchema,
  ShowNotificationInputSchema,
} from '@solomast/desktop-bridge';
import { app, dialog } from 'electron';

import { openSafeExternalUrl } from '../../app/security-guards';
import type { WindowManager } from '../../app/window-manager';
import type { SecureClipboard } from '../../core/clipboard';
import type { SharedConfigStore } from '../../core/config-store';
import type { DesktopLogger } from '../../core/logger';
import type { DesktopNotifier } from '../../core/notifications';
import type { CliInstallerService } from '../../modules/cli/installer';
import type { LocalDaemonService } from '../../modules/daemon/service';
import type { DesktopUpdateChecker } from '../../modules/updater/checker';
import { hasSystemProxyConfigured } from '../../network/proxy-env';
import type { PlatformAdapter } from '../../platform';
import { registerVerifiedIpc } from '../registry';

export interface SystemHandlerDeps {
  platform: PlatformAdapter;
  windows: WindowManager;
  clipboard: SecureClipboard;
  notifier: DesktopNotifier;
  cliInstaller: CliInstallerService;
  updater: DesktopUpdateChecker;
  configStore: SharedConfigStore;
  daemon: LocalDaemonService;
  logger: DesktopLogger;
}

/** Registers system metadata, safe external URLs, clipboard clear, notifications, CLI, updates, and diagnostics. */
export function registerSystemHandlers(deps: SystemHandlerDeps): void {
  registerVerifiedIpc(
    DESKTOP_CHANNELS.getAppInfo,
    EmptyInputSchema,
    async (): Promise<DesktopAppInfo> => ({
      version: app.getVersion(),
      platform: deps.platform.id,
      arch: process.arch,
      configDir: deps.platform.getConfigDir(),
      systemProxyDetected: hasSystemProxyConfigured(),
    }),
  );

  registerVerifiedIpc(
    DESKTOP_CHANNELS.openExternalUrl,
    OpenExternalUrlInputSchema,
    async (input) => {
      await openSafeExternalUrl(input.url);
    },
  );

  registerVerifiedIpc(
    DESKTOP_CHANNELS.copySecretWithAutoClear,
    CopySecretInputSchema,
    async (input) => {
      deps.clipboard.copySecret(input.value, input.clearAfterMs);
      return { copied: true, clearAfterMs: input.clearAfterMs };
    },
  );

  registerVerifiedIpc(
    DESKTOP_CHANNELS.showNotification,
    ShowNotificationInputSchema,
    async (input) => {
      deps.notifier.show(input.title, input.body, input.route);
    },
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.getCliStatus, EmptyInputSchema, async () =>
    deps.cliInstaller.getStatus(),
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.installCli, EmptyInputSchema, async () =>
    deps.cliInstaller.install(),
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.checkForUpdates, EmptyInputSchema, async () =>
    deps.updater.check(),
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.exportDiagnostics, EmptyInputSchema, async () => {
    const parent = deps.windows.getWindow();
    const saveOptions = {
      title: 'Export SoloMast Desktop Diagnostics',
      defaultPath: `solomast-desktop-diagnostics-${Date.now()}.json`,
      filters: [{ name: 'JSON', extensions: ['json'] }],
    };
    const result = parent
      ? await dialog.showSaveDialog(parent, saveOptions)
      : await dialog.showSaveDialog(saveOptions);

    if (result.canceled || !result.filePath) {
      return { canceled: true, filePath: null };
    }

    const [connection, daemon, cli, logs] = await Promise.all([
      deps.configStore.readConnection(),
      deps.daemon.getStatus(),
      deps.cliInstaller.getStatus(),
      deps.logger.readRecentLogs(),
    ]);

    const bundle = {
      exportedAt: new Date().toISOString(),
      app: {
        version: app.getVersion(),
        platform: deps.platform.id,
        arch: process.arch,
        systemProxyDetected: hasSystemProxyConfigured(),
      },
      connection: {
        configured: Boolean(connection.panelUrl),
        hostRole: connection.hostRole,
        hostingMode: connection.hostingMode,
        remotePaused: connection.remotePaused,
        lastConnectedAt: connection.lastConnectedAt,
      },
      daemon,
      cli,
      recentLogs: logs,
    };

    await writeFile(result.filePath, `${JSON.stringify(bundle, null, 2)}\n`, {
      encoding: 'utf8',
      mode: 0o600,
    });
    return { canceled: false, filePath: result.filePath };
  });
}
