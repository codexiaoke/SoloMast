import { AuthCardSection } from './sections/auth-card-section';
import { useLoginPage } from './use-login-page';

/** Standalone two-step authentication gate with TOTP 2FA and recovery code fallback. */
export function LoginPage() {
  const state = useLoginPage();

  return (
    <AuthCardSection
      workspaceName={state.workspace.name}
      panelEntry={state.workspace.panelEntry}
      theme={state.theme}
      onToggleTheme={state.toggleTheme}
      step={state.step}
      onBackToStep1={() => state.setStep('credentials')}
      account={state.account}
      onAccountChange={state.setAccount}
      password={state.password}
      onPasswordChange={state.setPassword}
      totpCode={state.totpCode}
      onTotpChange={state.setTotpCode}
      useRecovery={state.useRecovery}
      onToggleRecovery={state.setUseRecovery}
      recoveryCode={state.recoveryCode}
      onRecoveryChange={state.setRecoveryCode}
      trustedDevice={state.trustedDevice}
      onTrustedChange={state.setTrustedDevice}
      errors={state.errors}
      onSubmitStep1={state.submitStep1}
      onSubmitStep2={state.submitStep2}
    />
  );
}
