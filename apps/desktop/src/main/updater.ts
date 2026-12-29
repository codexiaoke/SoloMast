/**
 * Coordinates desktop shell update checks while leaving the independent Go
 * device background daemon untouched across desktop restarts.
 */
export class DesktopUpdater {
  async checkForUpdates(): Promise<{ available: boolean }> {
    // Signed auto-updater integration is scheduled for v1.1.
    return { available: false };
  }
}
