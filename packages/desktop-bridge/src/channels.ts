/**
 * Explicit allowlist of IPC channels shared between Electron main, preload,
 * and renderer bridge declarations. Raw ipcRenderer is never exposed.
 */
export const DESKTOP_CHANNELS = {
  pickProjectDirectory: 'project-import:pick-directory',
  getDaemonStatus: 'daemon:get-status',
  stopLocalShare: 'daemon:stop-local-share',
  getAppInfo: 'system:get-app-info',
  openExternalUrl: 'system:open-external-url',
} as const;

export type DesktopChannel = (typeof DESKTOP_CHANNELS)[keyof typeof DESKTOP_CHANNELS];
