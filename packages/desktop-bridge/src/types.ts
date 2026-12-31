import type {
  AgentMcpApplyResult,
  AgentMcpConfigureInput,
  AgentMcpPlan,
  DetectedAgent,
  RemoveSkillInput,
  SkillSyncStatus,
} from './domains/agents';
import type {
  PanelConnectionState,
  ProbePanelInput,
  ProbePanelResult,
  SavePanelConnectionInput,
} from './domains/connection';
import type {
  ActiveLocalShare,
  CheckTunnelInput,
  ConnectNetworkInput,
  CreateLocalPreviewInput,
  DaemonStatus,
  LocalNetwork,
  NetworkInvitationInput,
  NetworkOffer,
  NetworkRequestCode,
  SetHostRoleInput,
  SetRemotePausedInput,
  StopLocalShareInput,
  TunnelStatus,
} from './domains/daemon';
import type {
  CliStatus,
  CopySecretInput,
  DesktopAppInfo,
  DiagnosticsExportResult,
  OpenExternalUrlInput,
  ShowNotificationInput,
  UpdateCheckResult,
} from './domains/system';
import type {
  BindProjectDirectoryInput,
  CloneRepositoryInput,
  CloneRepositoryResult,
  LocalOpener,
  LocalSshKey,
  OpenProjectInToolInput,
  PickDirectoryResult,
  ProjectDirectoryBinding,
  ScanWorkspaceResult,
  UnbindProjectDirectoryInput,
} from './domains/workspace';

/** Unsubscribe handle returned by one-way desktop event listeners. */
export type DesktopUnsubscribe = () => void;

/**
 * Restricted, domain-grouped desktop capability bridge injected into
 * @solomast/workbench when running inside Electron. Returns null in browsers.
 */
export interface DesktopBridge {
  /** Single primary panel connection, probing, and TOFU certificate trust. */
  connection: {
    getState(): Promise<PanelConnectionState>;
    probe(input: ProbePanelInput): Promise<ProbePanelResult>;
    save(input: SavePanelConnectionInput): Promise<PanelConnectionState>;
    disconnect(): Promise<PanelConnectionState>;
  };

  /** Independent Go solomast-device control plane and three-tier host identity. */
  daemon: {
    getStatus(): Promise<DaemonStatus>;
    setHostRole(input: SetHostRoleInput): Promise<DaemonStatus>;
    setRemotePaused(input: SetRemotePausedInput): Promise<DaemonStatus>;
    requestNetwork(): Promise<NetworkRequestCode>;
    inspectNetwork(input: NetworkInvitationInput): Promise<NetworkOffer>;
    joinNetwork(input: NetworkInvitationInput): Promise<NetworkOffer>;
    listNetworks(): Promise<LocalNetwork[]>;
    /** Checks this host without creating or reserving an adapter. */
    checkTunnel(input: CheckTunnelInput): Promise<TunnelStatus>;
    connectNetwork(input: ConnectNetworkInput): Promise<LocalNetwork>;
    createLocalPreview(input: CreateLocalPreviewInput): Promise<ActiveLocalShare>;
    stopLocalPreview(input: StopLocalShareInput): Promise<{ stopped: boolean }>;
    stopLocalShare(input: StopLocalShareInput): Promise<{ stopped: boolean }>;
    emergencyUnbind(): Promise<DaemonStatus>;
  };

  /** Pluggable external coding agent adapters and auto-linked official skills. */
  agents: {
    detect(): Promise<DetectedAgent[]>;
    planMcp(input: AgentMcpConfigureInput): Promise<AgentMcpPlan>;
    applyMcp(input: AgentMcpConfigureInput): Promise<AgentMcpApplyResult>;
    getSkillStatus(): Promise<SkillSyncStatus>;
    syncSkills(): Promise<SkillSyncStatus>;
    removeSkill(input: RemoveSkillInput): Promise<SkillSyncStatus>;
  };

  /** Consented local project directories, bindings, Git clone, SSH keys, and openers. */
  workspace: {
    pickDirectory(): Promise<PickDirectoryResult>;
    scanDirectory(): Promise<ScanWorkspaceResult>;
    listBindings(): Promise<ProjectDirectoryBinding[]>;
    bindProject(input: BindProjectDirectoryInput): Promise<ProjectDirectoryBinding>;
    unbindProject(input: UnbindProjectDirectoryInput): Promise<{ removed: boolean }>;
    cloneRepository(input: CloneRepositoryInput): Promise<CloneRepositoryResult>;
    listLocalSshKeys(): Promise<LocalSshKey[]>;
    listOpeners(): Promise<LocalOpener[]>;
    openInTool(input: OpenProjectInToolInput): Promise<{ opened: boolean }>;
  };

  /** Shell metadata, safe external links, reliable clipboard clear, CLI, and updates. */
  system: {
    getAppInfo(): Promise<DesktopAppInfo>;
    openExternalUrl(input: OpenExternalUrlInput): Promise<void>;
    copySecret(input: CopySecretInput): Promise<{ copied: boolean; clearAfterMs: number }>;
    showNotification(input: ShowNotificationInput): Promise<void>;
    getCliStatus(): Promise<CliStatus>;
    installCli(): Promise<CliStatus>;
    checkForUpdates(): Promise<UpdateCheckResult>;
    exportDiagnostics(): Promise<DiagnosticsExportResult>;
  };

  /** One-way push notifications from Electron main to the renderer shell. */
  events: {
    onNavigateRoute(listener: (route: string) => void): DesktopUnsubscribe;
    onWindowVisibility(listener: (visible: boolean) => void): DesktopUnsubscribe;
    onDaemonStatusChanged(listener: (status: DaemonStatus) => void): DesktopUnsubscribe;
  };
}
