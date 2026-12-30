import {
  BrandMarkIcon,
  LockIcon,
  ShieldIcon,
  ThemeIcon,
} from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button, IconButton } from '../../../../../shared/components/ui/button';
import { TotpCodeInput } from '../../../../../shared/components/ui/totp-input';
import type { AuthStep } from '../use-login-page';

export interface AuthCardSectionProps {
  workspaceName: string;
  panelEntry: string;
  theme: 'dark' | 'light';
  onToggleTheme: () => void;
  step: AuthStep;
  onBackToStep1: () => void;
  account: string;
  onAccountChange: (next: string) => void;
  password: string;
  onPasswordChange: (next: string) => void;
  totpCode: string;
  onTotpChange: (next: string) => void;
  useRecovery: boolean;
  onToggleRecovery: (next: boolean) => void;
  recoveryCode: string;
  onRecoveryChange: (next: string) => void;
  trustedDevice: boolean;
  onTrustedChange: (next: boolean) => void;
  errors: { account?: string; password?: string; verify?: string };
  onSubmitStep1: (event: React.FormEvent) => void;
  onSubmitStep2: (event: React.FormEvent) => void;
}

/** Standalone HTTPS + TOTP login gate built on the machined dot-grid architectural stage. */
export function AuthCardSection({
  workspaceName,
  panelEntry,
  theme,
  onToggleTheme,
  step,
  onBackToStep1,
  account,
  onAccountChange,
  password,
  onPasswordChange,
  totpCode,
  onTotpChange,
  useRecovery,
  onToggleRecovery,
  recoveryCode,
  onRecoveryChange,
  trustedDevice,
  onTrustedChange,
  errors,
  onSubmitStep1,
  onSubmitStep2,
}: AuthCardSectionProps) {
  return (
    <div className="sm-auth-backdrop flex min-h-dvh flex-col items-center justify-center px-4 py-10">
      <div className="fixed right-4 top-4">
        <IconButton
          label={theme === 'dark' ? '切换浅色外观' : '切换深色外观'}
          onClick={onToggleTheme}
        >
          <ThemeIcon size={15} />
        </IconButton>
      </div>

      <div className="w-full max-w-[416px] space-y-4">
        <div className="flex flex-col items-center text-center">
          <span className="inline-flex h-10 w-10 items-center justify-center rounded-[10px] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)] text-[var(--sm-text)] shadow-[var(--sm-module-shadow)]">
            <BrandMarkIcon size={18} />
          </span>
          <h1 className="mt-3 text-[18px] font-semibold text-[var(--sm-text)]">
            登录 SoloMast 控制台
          </h1>
          <p className="mt-1 text-[12.5px] text-[var(--sm-text-muted)]">
            {workspaceName} · 强制 HTTPS 与双因素动态码校验
          </p>
        </div>

        <div className="sm-module-surface rounded-[var(--sm-radius-xl)] border border-[var(--sm-hairline-strong)] p-5">
          <div className="mb-4 flex flex-wrap items-center justify-between gap-2 border-b border-[var(--sm-hairline)] pb-3">
            <Badge tone="ok">
              <LockIcon size={11} />
              TLS 1.3 · 隐藏入口
            </Badge>
            <span className="sm-mono text-[11px] text-[var(--sm-text-muted)]">{panelEntry}</span>
          </div>

          {step === 'credentials' ? (
            <form noValidate onSubmit={onSubmitStep1} className="space-y-3.5">
              <div className="space-y-1.5">
                <label
                  htmlFor="auth-account"
                  className="block text-[12px] font-medium text-[var(--sm-text)]"
                >
                  管理员账号
                </label>
                <input
                  id="auth-account"
                  type="text"
                  autoComplete="username"
                  value={account}
                  onChange={(event) => onAccountChange(event.target.value)}
                  className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[13px] text-[var(--sm-text)] focus:border-[var(--sm-focus-ring)]"
                />
                {errors.account ? (
                  <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{errors.account}</p>
                ) : null}
              </div>

              <div className="space-y-1.5">
                <label
                  htmlFor="auth-password"
                  className="block text-[12px] font-medium text-[var(--sm-text)]"
                >
                  主口令
                </label>
                <input
                  id="auth-password"
                  type="password"
                  autoComplete="current-password"
                  value={password}
                  onChange={(event) => onPasswordChange(event.target.value)}
                  className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[13px] text-[var(--sm-text)] focus:border-[var(--sm-focus-ring)]"
                />
                {errors.password ? (
                  <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{errors.password}</p>
                ) : null}
              </div>

              <Button variant="primary" size="lg" type="submit" className="w-full">
                下一步：TOTP 双因素核验
              </Button>
            </form>
          ) : (
            <form noValidate onSubmit={onSubmitStep2} className="space-y-4">
              <div className="flex items-center justify-between gap-2">
                <span className="inline-flex items-center gap-1.5 text-[12.5px] font-semibold text-[var(--sm-text)]">
                  <ShieldIcon size={14} className="text-[var(--sm-tint-indigo-fg)]" />
                  {useRecovery ? '输入一次性应急恢复码' : '输入 6 位验证器动态码'}
                </span>
                <button
                  type="button"
                  onClick={() => onToggleRecovery(!useRecovery)}
                  className="inline-flex min-h-[26px] cursor-pointer items-center rounded px-1.5 text-[11.5px] text-[var(--sm-tint-indigo-fg)] hover:underline"
                >
                  {useRecovery ? '改用 TOTP 动态码' : '使用恢复码'}
                </button>
              </div>

              {useRecovery ? (
                <input
                  type="text"
                  value={recoveryCode}
                  onChange={(event) => onRecoveryChange(event.target.value)}
                  placeholder="例如：SM7K-92PX-4Q8A"
                  aria-label="一次性应急恢复码"
                  className="sm-mono w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2.5 text-center text-[14px] uppercase text-[var(--sm-text)] focus:border-[var(--sm-focus-ring)]"
                />
              ) : (
                <div className="flex flex-col items-center gap-2">
                  <TotpCodeInput
                    value={totpCode}
                    onChange={onTotpChange}
                    invalid={Boolean(errors.verify)}
                  />
                  <button
                    type="button"
                    onClick={() => onTotpChange('482910')}
                    className="sm-mono inline-flex min-h-[26px] cursor-pointer items-center rounded px-2 text-[11px] text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]"
                  >
                    填入演示动态码 482–910
                  </button>
                </div>
              )}

              {errors.verify ? (
                <p className="text-center text-[11.5px] text-[var(--sm-tint-coral-fg)]">
                  {errors.verify}
                </p>
              ) : null}

              <label className="flex min-h-[26px] cursor-pointer items-center gap-2 text-[12px] text-[var(--sm-text-muted)]">
                <input
                  type="checkbox"
                  checked={trustedDevice}
                  onChange={(event) => onTrustedChange(event.target.checked)}
                  className="sm-checkbox"
                />
                <span>信任此设备 14 天（高危生产发布仍需单独 TOTP 复核）</span>
              </label>

              <div className="flex items-center gap-2">
                <Button variant="secondary" size="lg" onClick={onBackToStep1} className="w-24">
                  返回
                </Button>
                <Button variant="primary" size="lg" type="submit" className="flex-1">
                  验证并进入控制台
                </Button>
              </div>
            </form>
          )}
        </div>

        <p className="text-center text-[11px] text-[var(--sm-text-muted)]">
          所有外部 Agent 凭独立受限 Token 接入，严禁共享管理员会话 Cookie
        </p>
      </div>
    </div>
  );
}
