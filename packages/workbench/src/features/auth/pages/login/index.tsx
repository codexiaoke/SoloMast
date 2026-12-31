import { AuthCardSection } from './sections/auth-card-section';
import { useLoginPage } from './use-login-page';

/** Standalone authentication gate supporting initial Bootstrap and username/password login. */
export function LoginPage() {
  const state = useLoginPage();

  return (
    <>
      <div aria-hidden="true" className="sm-desktop-drag fixed left-20 right-14 top-0 h-10" />
      <AuthCardSection
        loading={state.authStatus === 'loading'}
        isBootstrap={state.isBootstrap}
        theme={state.theme}
        onToggleTheme={state.toggleTheme}
        username={state.username}
        onUsernameChange={state.setUsername}
        password={state.password}
        onPasswordChange={state.setPassword}
        displayName={state.displayName}
        onDisplayNameChange={state.setDisplayName}
        workspaceName={state.workspaceName}
        onWorkspaceNameChange={state.setWorkspaceName}
        submitting={state.submitting}
        errors={state.errors}
        onSubmit={(event) => {
          void state.handleSubmit(event);
        }}
      />
    </>
  );
}
