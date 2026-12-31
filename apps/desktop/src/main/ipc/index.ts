import type { WindowManager } from '../app/window-manager';
import type { SecureClipboard } from '../core/clipboard';
import type { SharedConfigStore } from '../core/config-store';
import type { DesktopLogger } from '../core/logger';
import type { DesktopNotifier } from '../core/notifications';
import type { AgentAdapterRegistry } from '../modules/agents/registry';
import type { AgentSkillManager } from '../modules/agents/skills';
import type { CliInstallerService } from '../modules/cli/installer';
import type { LocalDaemonService } from '../modules/daemon/service';
import type { DesktopUpdateChecker } from '../modules/updater/checker';
import type { ProjectBindingManager } from '../modules/workspace/bindings';
import type { WorkspaceOpenerService } from '../modules/workspace/openers';
import type { PanelLocalProxy } from '../network/panel-proxy';
import type { PlatformAdapter } from '../platform';
import { registerAgentHandlers } from './handlers/agents';
import { registerConnectionHandlers } from './handlers/connection';
import { registerDaemonHandlers } from './handlers/daemon';
import { registerSystemHandlers } from './handlers/system';
import { registerWorkspaceHandlers } from './handlers/workspace';

export interface DesktopIpcDeps {
  platform: PlatformAdapter;
  configStore: SharedConfigStore;
  logger: DesktopLogger;
  clipboard: SecureClipboard;
  notifier: DesktopNotifier;
  panelProxy: PanelLocalProxy;
  windows: WindowManager;
  daemon: LocalDaemonService;
  agents: AgentAdapterRegistry;
  skills: AgentSkillManager;
  bindings: ProjectBindingManager;
  openers: WorkspaceOpenerService;
  cliInstaller: CliInstallerService;
  updater: DesktopUpdateChecker;
}

/** Registers every domain-scoped desktop IPC handler through the verified gateway. */
export function registerAllIpcHandlers(deps: DesktopIpcDeps): void {
  registerConnectionHandlers({
    daemon: deps.daemon,
    configStore: deps.configStore,
    panelProxy: deps.panelProxy,
  });
  registerDaemonHandlers({
    daemon: deps.daemon,
    notifier: deps.notifier,
  });
  registerAgentHandlers(deps.agents, deps.skills);
  registerWorkspaceHandlers({
    windows: deps.windows,
    bindings: deps.bindings,
    openers: deps.openers,
  });
  registerSystemHandlers({
    platform: deps.platform,
    windows: deps.windows,
    clipboard: deps.clipboard,
    notifier: deps.notifier,
    cliInstaller: deps.cliInstaller,
    updater: deps.updater,
    configStore: deps.configStore,
    daemon: deps.daemon,
    logger: deps.logger,
  });
}
