import {
  DESKTOP_CHANNELS,
  type DesktopBridge,
  type OpenExternalUrlInput,
  type StopLocalShareInput,
} from '@solomast/desktop-bridge';
import { contextBridge, ipcRenderer } from 'electron';

const bridge: DesktopBridge = {
  pickProjectDirectory: () => ipcRenderer.invoke(DESKTOP_CHANNELS.pickProjectDirectory),
  getDaemonStatus: () => ipcRenderer.invoke(DESKTOP_CHANNELS.getDaemonStatus),
  stopLocalShare: (input: StopLocalShareInput) =>
    ipcRenderer.invoke(DESKTOP_CHANNELS.stopLocalShare, input),
  getAppInfo: () => ipcRenderer.invoke(DESKTOP_CHANNELS.getAppInfo),
  openExternalUrl: (input: OpenExternalUrlInput) =>
    ipcRenderer.invoke(DESKTOP_CHANNELS.openExternalUrl, input),
};

// Expose only the explicit DesktopBridge allowlist; never expose raw ipcRenderer.
contextBridge.exposeInMainWorld('solomastDesktop', bridge);
