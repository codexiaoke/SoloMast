import type {
  DaemonStatus,
  DesktopAppInfo,
  OpenExternalUrlInput,
  PickDirectoryResult,
  StopLocalShareInput,
} from './schemas';

/**
 * Restricted desktop capability bridge injected into @solomast/workbench when
 * running inside Electron. Returns null in standard Web browsers.
 */
export interface DesktopBridge {
  /** Opens a native OS folder picker scoped strictly to user-selected directories. */
  pickProjectDirectory(): Promise<PickDirectoryResult>;
  /** Queries the independent Go device background service status via local IPC. */
  getDaemonStatus(): Promise<DaemonStatus>;
  /** Requests the Go device daemon to terminate a specific active local share. */
  stopLocalShare(input: StopLocalShareInput): Promise<{ stopped: boolean }>;
  /** Reads Electron shell version and host platform metadata. */
  getAppInfo(): Promise<DesktopAppInfo>;
  /** Opens a validated http(s) link in the user's default system browser. */
  openExternalUrl(input: OpenExternalUrlInput): Promise<void>;
}
