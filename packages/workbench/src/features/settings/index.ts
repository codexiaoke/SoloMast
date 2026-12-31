/** Manages workspace credentials for external MCP clients. */
export { AgentCredentialsPage } from './pages/agent-credentials';
/** Provides project-aware configuration publishing and runtime access. */
export { ConfigurationPage } from './pages/configuration';
/** Manages Electron desktop host role, local previews, CLI registration, and primary panel link. */
export { DesktopClientSettingsPage } from './pages/desktop-client';
/** Account security, TOTP two-factor, session management, and redacted audit log center. */
export { AccountSecurityPage } from './pages/security';
/** Public entry exports for the platform governance, secrets, and connections domain feature. */
export {
  SettingsHubPage,
  type SettingsHubPageProps,
  type SettingsTab,
} from './pages/settings-hub';
/** Allows application forms to request a single password with explicit selection. */
export { VaultPasswordPicker } from './pages/settings-hub/dialogs/vault-password-picker';
/** Team workspaces, members, invitations, member groups, project RBAC, and admin accounts. */
export { TeamManagementPage } from './pages/team';
