import type { DaemonStatus } from '@solomast/desktop-bridge';

/**
 * Local IPC client connecting the Electron shell to the independent Go device
 * background service (Unix socket / Windows named pipe). Electron never owns
 * database tunnels or frpc directly so quitting desktop preserves active shares.
 */
export class LocalDaemonClient {
  async getStatus(): Promise<DaemonStatus> {
    // M0 scaffold: local Unix socket / named pipe probing lands in M2/M3.
    return {
      connected: false,
      hostingMode: 'unpaired',
      privilegeMode: 'none',
      activeShares: 0,
    };
  }

  async stopLocalShare(_shareId: string): Promise<{ stopped: boolean }> {
    return { stopped: false };
  }
}
