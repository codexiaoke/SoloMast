/**
 * Explicit allowlist of IPC request/response channels grouped by domain.
 * Raw ipcRenderer is never exposed to the renderer bundle.
 */
export const DESKTOP_CHANNELS = {
  // Connection domain
  getConnectionState: 'connection:get-state',
  probePanel: 'connection:probe-panel',
  savePanelConnection: 'connection:save',
  disconnectPanel: 'connection:disconnect',

  // Daemon domain (Go solomast-device local control plane)
  getDaemonStatus: 'daemon:get-status',
  setHostRole: 'daemon:set-host-role',
  setRemotePaused: 'daemon:set-remote-paused',
  requestNetwork: 'daemon:request-network',
  inspectNetwork: 'daemon:inspect-network',
  joinNetwork: 'daemon:join-network',
  listNetworks: 'daemon:list-networks',
  checkTunnel: 'daemon:check-tunnel',
  connectNetwork: 'daemon:connect-network',
  createLocalPreview: 'daemon:create-preview',
  stopLocalPreview: 'daemon:stop-preview',
  stopLocalShare: 'daemon:stop-local-share',
  emergencyUnbind: 'daemon:emergency-unbind',

  // Agents domain (extensible external agent adapters & auto-linked skills)
  detectAgents: 'agents:detect',
  planAgentMcp: 'agents:plan-mcp',
  applyAgentMcp: 'agents:apply-mcp',
  getSkillStatus: 'agents:get-skill-status',
  syncSkills: 'agents:sync-skills',
  removeSkill: 'agents:remove-skill',

  // Workspace domain (consented local directories & dev tools)
  pickProjectDirectory: 'workspace:pick-directory',
  scanWorkspaceDirectory: 'workspace:scan-directory',
  listProjectBindings: 'workspace:list-bindings',
  bindProjectDirectory: 'workspace:bind-project',
  unbindProjectDirectory: 'workspace:unbind-project',
  cloneRepository: 'workspace:clone-repository',
  listLocalSshKeys: 'workspace:list-ssh-keys',
  listLocalOpeners: 'workspace:list-openers',
  openProjectInTool: 'workspace:open-in-tool',

  // System domain
  getAppInfo: 'system:get-app-info',
  openExternalUrl: 'system:open-external-url',
  copySecretWithAutoClear: 'system:copy-secret',
  showNotification: 'system:show-notification',
  getCliStatus: 'system:get-cli-status',
  installCli: 'system:install-cli',
  checkForUpdates: 'system:check-updates',
  exportDiagnostics: 'system:export-diagnostics',
} as const;

/**
 * Explicit allowlist of one-way main-to-renderer push event channels.
 */
export const DESKTOP_EVENTS = {
  navigateRoute: 'event:navigate-route',
  windowVisibility: 'event:window-visibility',
  daemonStatusChanged: 'event:daemon-status-changed',
} as const;

export type DesktopChannel = (typeof DESKTOP_CHANNELS)[keyof typeof DESKTOP_CHANNELS];
export type DesktopEventChannel = (typeof DESKTOP_EVENTS)[keyof typeof DESKTOP_EVENTS];
