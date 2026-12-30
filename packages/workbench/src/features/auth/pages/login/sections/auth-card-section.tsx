import { BrandMarkIcon, LockIcon, ThemeIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button, IconButton } from '../../../../../shared/components/ui/button';
import { Skeleton } from '../../../../../shared/components/ui/skeleton';
import type { AuthFormErrors } from '../use-login-page';

export interface AuthCardSectionProps {
  loading: boolean;
  isBootstrap: boolean;
  theme: 'dark' | 'light';
  onToggleTheme: () => void;
  username: string;
  onUsernameChange: (next: string) => void;
  password: string;
  onPasswordChange: (next: string) => void;
  displayName: string;
  onDisplayNameChange: (next: string) => void;
  workspaceName: string;
  onWorkspaceNameChange: (next: string) => void;
  submitting: boolean;
  errors: AuthFormErrors;
  onSubmit: (event: React.FormEvent) => void;
}

/** Standalone Bootstrap & Username/Password authentication card on the dot-grid stage. */
export function AuthCardSection({
  loading,
  isBootstrap,
  theme,
  onToggleTheme,
  username,
  onUsernameChange,
  password,
  onPasswordChange,
  displayName,
  onDisplayNameChange,
  workspaceName,
  onWorkspaceNameChange,
  submitting,
  errors,
  onSubmit,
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

      <div className="w-full max-w-[420px] space-y-4">
        <div className="flex flex-col items-center text-center">
          <span className="inline-flex h-10 w-10 items-center justify-center rounded-[10px] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)] text-[var(--sm-text)] shadow-[var(--sm-module-shadow)]">
            <BrandMarkIcon size={18} />
          </span>
          <h1 className="mt-3 text-[18px] font-semibold text-[var(--sm-text)]">
            {isBootstrap ? '初始化 SoloMast 面板' : '登录 SoloMast 控制台'}
          </h1>
          <p className="mt-1 text-[12.5px] text-[var(--sm-text-muted)]">
            {isBootstrap
              ? '欢迎使用 SoloMast，请先创建管理员账号与默认工作空间'
              : '输入管理员用户名与口令继续'}
          </p>
        </div>

        <div className="sm-module-surface rounded-[var(--sm-radius-xl)] border border-[var(--sm-hairline-strong)] p-5">
          {isBootstrap ? (
            <div className="mb-4 flex items-center justify-between gap-2 border-b border-[var(--sm-hairline)] pb-3">
              <Badge tone="accent">
                <LockIcon size={11} />
                首次初始化
              </Badge>
            </div>
          ) : null}

          {loading ? (
            <div role="status" aria-label="正在检测面板状态" className="space-y-4 py-1">
              <div className="space-y-2">
                <Skeleton className="h-3.5 w-20" />
                <Skeleton className="h-9 w-full" />
              </div>
              <div className="space-y-2">
                <Skeleton className="h-3.5 w-16" />
                <Skeleton className="h-9 w-full" />
              </div>
              <Skeleton className="h-10 w-full" />
            </div>
          ) : (
            <form noValidate onSubmit={onSubmit} className="space-y-3.5">
              <div className="space-y-1.5">
                <label
                  htmlFor="auth-username"
                  className="block text-[12px] font-medium text-[var(--sm-text)]"
                >
                  管理员用户名
                </label>
                <input
                  id="auth-username"
                  type="text"
                  autoComplete="username"
                  placeholder="例如：xiaoke"
                  value={username}
                  onChange={(event) => onUsernameChange(event.target.value)}
                  className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
                />
                {errors.username ? (
                  <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{errors.username}</p>
                ) : null}
              </div>

              <div className="space-y-1.5">
                <label
                  htmlFor="auth-password"
                  className="block text-[12px] font-medium text-[var(--sm-text)]"
                >
                  {isBootstrap ? '主口令（至少 8 位）' : '主口令'}
                </label>
                <input
                  id="auth-password"
                  type="password"
                  autoComplete={isBootstrap ? 'new-password' : 'current-password'}
                  placeholder={isBootstrap ? '请设置至少 8 位口令' : '输入管理员主口令'}
                  value={password}
                  onChange={(event) => onPasswordChange(event.target.value)}
                  className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
                />
                {errors.password ? (
                  <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{errors.password}</p>
                ) : null}
              </div>

              {isBootstrap ? (
                <>
                  <div className="space-y-1.5">
                    <label
                      htmlFor="auth-display-name"
                      className="block text-[12px] font-medium text-[var(--sm-text)]"
                    >
                      显示名称（可选）
                    </label>
                    <input
                      id="auth-display-name"
                      type="text"
                      placeholder="例如：小克"
                      value={displayName}
                      onChange={(event) => onDisplayNameChange(event.target.value)}
                      className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
                    />
                  </div>

                  <div className="space-y-1.5">
                    <label
                      htmlFor="auth-workspace-name"
                      className="block text-[12px] font-medium text-[var(--sm-text)]"
                    >
                      默认个人工作空间名称
                    </label>
                    <input
                      id="auth-workspace-name"
                      type="text"
                      placeholder="例如：小克的个人工作台"
                      value={workspaceName}
                      onChange={(event) => onWorkspaceNameChange(event.target.value)}
                      className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
                    />
                  </div>
                </>
              ) : null}

              {errors.submit ? (
                <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-tint-coral-border)] bg-[var(--sm-tint-coral-bg)] px-3 py-2 text-[12px] text-[var(--sm-tint-coral-fg)]">
                  {errors.submit}
                </div>
              ) : null}

              <Button
                variant="primary"
                size="lg"
                type="submit"
                disabled={submitting}
                className="w-full"
              >
                {submitting
                  ? isBootstrap
                    ? '正在初始化管理员…'
                    : '正在登录…'
                  : isBootstrap
                    ? '完成初始化并进入控制台'
                    : '登录控制台'}
              </Button>
            </form>
          )}
        </div>

        <p className="text-center text-[11px] text-[var(--sm-text-muted)]">
          外部 Agent 使用独立受限凭证接入，与管理员登录会话完全隔离
        </p>
      </div>
    </div>
  );
}
