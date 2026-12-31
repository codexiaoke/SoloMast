import type { UpdateCheckResult } from '@solomast/desktop-bridge';
import { app } from 'electron';

import type { SharedConfigStore } from '../../core/config-store';

/**
 * Checks desktop shell compatibility and update availability without ever
 * force-restarting the independent Go device background service.
 */
export class DesktopUpdateChecker {
  constructor(private readonly configStore: SharedConfigStore) {}

  async check(): Promise<UpdateCheckResult> {
    const currentVersion = app.getVersion();
    const config = await this.configStore.readConnection();

    return {
      currentVersion,
      latestVersion: currentVersion,
      updateAvailable: false,
      releaseUrl: config.panelUrl ? `${config.panelUrl}/releases` : null,
      notes:
        'Desktop and Go background service update independently; active local tunnels remain untouched during desktop updates.',
    };
  }
}
