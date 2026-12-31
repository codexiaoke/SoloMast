import type {
  AgentMcpConfigureInput,
  BindProjectDirectoryInput,
  CheckTunnelInput,
  CloneRepositoryInput,
  ConnectNetworkInput,
  CopySecretInput,
  CreateLocalPreviewInput,
  DaemonStatus,
  DesktopBridge,
  NetworkInvitationInput,
  OpenExternalUrlInput,
  OpenProjectInToolInput,
  ProbePanelInput,
  RemoveSkillInput,
  SavePanelConnectionInput,
  SetHostRoleInput,
  SetRemotePausedInput,
  ShowNotificationInput,
  StopLocalShareInput,
  UnbindProjectDirectoryInput,
} from '@solomast/desktop-bridge';
// Import channel constants from the zero-dependency subpath so sandboxed preload never requires zod.
import { DESKTOP_CHANNELS, DESKTOP_EVENTS } from '@solomast/desktop-bridge/channels';
import { contextBridge, type IpcRendererEvent, ipcRenderer } from 'electron';

function subscribeEvent<TPayload>(
  channel: string,
  listener: (payload: TPayload) => void,
): () => void {
  const wrapped = (_event: IpcRendererEvent, payload: TPayload) => {
    listener(payload);
  };
  ipcRenderer.on(channel, wrapped);
  return () => {
    ipcRenderer.removeListener(channel, wrapped);
  };
}

const bridge: DesktopBridge = {
  connection: {
    getState: () => ipcRenderer.invoke(DESKTOP_CHANNELS.getConnectionState),
    probe: (input: ProbePanelInput) => ipcRenderer.invoke(DESKTOP_CHANNELS.probePanel, input),
    save: (input: SavePanelConnectionInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.savePanelConnection, input),
    disconnect: () => ipcRenderer.invoke(DESKTOP_CHANNELS.disconnectPanel),
  },
  daemon: {
    getStatus: () => ipcRenderer.invoke(DESKTOP_CHANNELS.getDaemonStatus),
    setHostRole: (input: SetHostRoleInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.setHostRole, input),
    setRemotePaused: (input: SetRemotePausedInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.setRemotePaused, input),
    requestNetwork: () => ipcRenderer.invoke(DESKTOP_CHANNELS.requestNetwork),
    inspectNetwork: (input: NetworkInvitationInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.inspectNetwork, input),
    joinNetwork: (input: NetworkInvitationInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.joinNetwork, input),
    listNetworks: () => ipcRenderer.invoke(DESKTOP_CHANNELS.listNetworks),
    checkTunnel: (input: CheckTunnelInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.checkTunnel, input),
    connectNetwork: (input: ConnectNetworkInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.connectNetwork, input),
    createLocalPreview: (input: CreateLocalPreviewInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.createLocalPreview, input),
    stopLocalPreview: (input: StopLocalShareInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.stopLocalPreview, input),
    stopLocalShare: (input: StopLocalShareInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.stopLocalShare, input),
    emergencyUnbind: () => ipcRenderer.invoke(DESKTOP_CHANNELS.emergencyUnbind),
  },
  agents: {
    detect: () => ipcRenderer.invoke(DESKTOP_CHANNELS.detectAgents),
    planMcp: (input: AgentMcpConfigureInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.planAgentMcp, input),
    applyMcp: (input: AgentMcpConfigureInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.applyAgentMcp, input),
    getSkillStatus: () => ipcRenderer.invoke(DESKTOP_CHANNELS.getSkillStatus),
    syncSkills: () => ipcRenderer.invoke(DESKTOP_CHANNELS.syncSkills),
    removeSkill: (input: RemoveSkillInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.removeSkill, input),
  },
  workspace: {
    pickDirectory: () => ipcRenderer.invoke(DESKTOP_CHANNELS.pickProjectDirectory),
    scanDirectory: () => ipcRenderer.invoke(DESKTOP_CHANNELS.scanWorkspaceDirectory),
    listBindings: () => ipcRenderer.invoke(DESKTOP_CHANNELS.listProjectBindings),
    bindProject: (input: BindProjectDirectoryInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.bindProjectDirectory, input),
    unbindProject: (input: UnbindProjectDirectoryInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.unbindProjectDirectory, input),
    cloneRepository: (input: CloneRepositoryInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.cloneRepository, input),
    listLocalSshKeys: () => ipcRenderer.invoke(DESKTOP_CHANNELS.listLocalSshKeys),
    listOpeners: () => ipcRenderer.invoke(DESKTOP_CHANNELS.listLocalOpeners),
    openInTool: (input: OpenProjectInToolInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.openProjectInTool, input),
  },
  system: {
    getAppInfo: () => ipcRenderer.invoke(DESKTOP_CHANNELS.getAppInfo),
    openExternalUrl: (input: OpenExternalUrlInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.openExternalUrl, input),
    copySecret: (input: CopySecretInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.copySecretWithAutoClear, input),
    showNotification: (input: ShowNotificationInput) =>
      ipcRenderer.invoke(DESKTOP_CHANNELS.showNotification, input),
    getCliStatus: () => ipcRenderer.invoke(DESKTOP_CHANNELS.getCliStatus),
    installCli: () => ipcRenderer.invoke(DESKTOP_CHANNELS.installCli),
    checkForUpdates: () => ipcRenderer.invoke(DESKTOP_CHANNELS.checkForUpdates),
    exportDiagnostics: () => ipcRenderer.invoke(DESKTOP_CHANNELS.exportDiagnostics),
  },
  events: {
    onNavigateRoute: (listener: (route: string) => void) =>
      subscribeEvent(DESKTOP_EVENTS.navigateRoute, listener),
    onWindowVisibility: (listener: (visible: boolean) => void) =>
      subscribeEvent(DESKTOP_EVENTS.windowVisibility, listener),
    onDaemonStatusChanged: (listener: (status: DaemonStatus) => void) =>
      subscribeEvent(DESKTOP_EVENTS.daemonStatusChanged, listener),
  },
};

// Expose only the explicit domain-grouped DesktopBridge allowlist; never expose raw ipcRenderer.
contextBridge.exposeInMainWorld('solomastDesktop', bridge);
