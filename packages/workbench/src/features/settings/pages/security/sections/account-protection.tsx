import type { AuthMeResponse, TotpSetupResponse } from '@solomast/api-client';
import { useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { PasswordCard } from './password-card';

const SEC_INPUT_CLS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] transition-colors hover:border-[var(--sm-border-hover)] focus:border-[var(--sm-focus-ring)] focus:outline-none';

export interface AccountProtectionSectionProps {
  profile: AuthMeResponse | undefined;
  settingUpTotp: boolean;
  confirmingTotp: boolean;
  disablingTotp: boolean;
  changingPassword: boolean;
  onSetupTotp: () => Promise<TotpSetupResponse>;
  onConfirmTotp: (code: string) => Promise<string[]>;
  onDisableTotp: (password: string, code?: string) => Promise<void>;
  onChangePassword: (
    currentPassword: string,
    newPassword: string,
    revokeOtherSessions: boolean,
  ) => Promise<void>;
}

function errMsg(err: unknown, fallback: string): string {
  if (err && typeof err === 'object' && 'message' in err && typeof err.message === 'string') {
    return err.message;
  }
  return fallback;
}

/** TOTP enrollment/disablement and password rotation cards for the signed-in account. */
export function AccountProtectionSection({
  profile,
  settingUpTotp,
  confirmingTotp,
  disablingTotp,
  changingPassword,
  onSetupTotp,
  onConfirmTotp,
  onDisableTotp,
  onChangePassword,
}: AccountProtectionSectionProps) {
  const toast = useToastStore((s) => s.show);
  const [setupData, setSetupData] = useState<TotpSetupResponse | null>(null);
  const [totpCode, setTotpCode] = useState('');
  const [recoveryCodes, setRecoveryCodes] = useState<string[]>([]);
  const [disablePass, setDisablePass] = useState('');
  const [disableCode, setDisableCode] = useState('');
  const [totpError, setTotpError] = useState('');

  const totpEnabled = Boolean(profile?.totpEnabled);

  const copyText = async (value: string, label: string) => {
    try {
      await navigator.clipboard.writeText(value);
      toast(`已复制${label}`);
    } catch {
      toast('复制失败，请手动选中复制');
    }
  };

  const handleStartTotp = async () => {
    setTotpError('');
    try {
      const data = await onSetupTotp();
      setSetupData(data);
      setRecoveryCodes([]);
      setTotpCode('');
    } catch (err) {
      setTotpError(errMsg(err, '初始化两步验证失败'));
    }
  };

  const handleConfirmTotp = async (e: React.FormEvent) => {
    e.preventDefault();
    setTotpError('');
    try {
      const codes = await onConfirmTotp(totpCode.trim());
      setRecoveryCodes(codes);
      setSetupData(null);
      setTotpCode('');
    } catch (err) {
      setTotpError(errMsg(err, '动态码校验失败，请核对验证器时间'));
    }
  };

  const handleDisableTotp = async (e: React.FormEvent) => {
    e.preventDefault();
    setTotpError('');
    try {
      await onDisableTotp(disablePass, disableCode.trim() || undefined);
      setDisablePass('');
      setDisableCode('');
      setRecoveryCodes([]);
    } catch (err) {
      setTotpError(errMsg(err, '关闭两步验证失败，请核对密码或验证码'));
    }
  };

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
      <section className="space-y-4 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-card)] p-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-[14px] font-semibold text-[var(--sm-text)]">两步验证 (TOTP)</h2>
            <p className="mt-0.5 text-[12px] text-[var(--sm-text-muted)]">
              支持 Google Authenticator、1Password、Bitwarden 等标准验证器。
            </p>
          </div>
          <Badge tone={totpEnabled ? 'ok' : 'warn'}>{totpEnabled ? '已开启' : '未开启'}</Badge>
        </div>

        {recoveryCodes.length > 0 ? (
          <div className="space-y-2 rounded-[var(--sm-radius-lg)] border border-[var(--sm-tint-emerald-border)] bg-[var(--sm-tint-emerald-bg)] p-3">
            <div className="flex items-center justify-between gap-2">
              <span className="text-[12px] font-semibold text-[var(--sm-tint-emerald-fg)]">
                一次性备用恢复码（仅展示这一次）
              </span>
              <Button
                variant="secondary"
                size="sm"
                onClick={() => void copyText(recoveryCodes.join('\n'), '恢复码')}
              >
                全部复制
              </Button>
            </div>
            <div className="grid grid-cols-2 gap-1.5">
              {recoveryCodes.map((code) => (
                <code
                  key={code}
                  className="sm-mono rounded bg-[var(--sm-bg-shell)] px-2 py-1 text-center text-[11.5px] text-[var(--sm-text)]"
                >
                  {code}
                </code>
              ))}
            </div>
          </div>
        ) : null}

        {!totpEnabled && !setupData ? (
          <Button disabled={settingUpTotp} onClick={() => void handleStartTotp()}>
            {settingUpTotp ? '生成密钥中…' : '开启 TOTP 两步验证'}
          </Button>
        ) : null}

        {!totpEnabled && setupData ? (
          <form onSubmit={(e) => void handleConfirmTotp(e)} className="space-y-3">
            <div className="space-y-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3 text-[12px]">
              <div className="flex items-center justify-between gap-2">
                <span className="text-[var(--sm-text-muted)]">手工密钥 (Base32)</span>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => void copyText(setupData.secret, 'TOTP 密钥')}
                >
                  复制密钥
                </Button>
              </div>
              <code className="sm-mono block break-all text-[12.5px] font-semibold text-[var(--sm-text)]">
                {setupData.secret}
              </code>
              <div className="flex items-center justify-between gap-2 border-t border-[var(--sm-hairline)] pt-2">
                <span className="truncate text-[11px] text-[var(--sm-text-muted)]">
                  {setupData.otpauthUri}
                </span>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => void copyText(setupData.otpauthUri, 'otpauth 链接')}
                >
                  复制 URI
                </Button>
              </div>
            </div>

            <div className="flex items-center gap-2">
              <input
                required
                inputMode="numeric"
                maxLength={6}
                value={totpCode}
                onChange={(e) => setTotpCode(e.target.value)}
                placeholder="输入验证器 6 位动态码"
                className={SEC_INPUT_CLS}
              />
              <Button type="submit" disabled={confirmingTotp || totpCode.trim().length !== 6}>
                {confirmingTotp ? '验证中…' : '确认开启'}
              </Button>
              <Button variant="ghost" onClick={() => setSetupData(null)}>
                取消
              </Button>
            </div>
          </form>
        ) : null}

        {totpEnabled ? (
          <form onSubmit={(e) => void handleDisableTotp(e)} className="space-y-3">
            <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
              <input
                type="password"
                required
                value={disablePass}
                onChange={(e) => setDisablePass(e.target.value)}
                placeholder="输入当前登录密码"
                className={SEC_INPUT_CLS}
              />
              <input
                value={disableCode}
                onChange={(e) => setDisableCode(e.target.value)}
                placeholder="6 位动态码或恢复码（可选）"
                className={SEC_INPUT_CLS}
              />
            </div>
            <Button variant="danger-outline" type="submit" disabled={disablingTotp || !disablePass}>
              {disablingTotp ? '关闭中…' : '关闭两步验证'}
            </Button>
          </form>
        ) : null}

        {totpError ? (
          <p className="text-[12px] text-[var(--sm-tint-coral-fg)]">{totpError}</p>
        ) : null}
      </section>

      <PasswordCard pending={changingPassword} onSubmit={onChangePassword} />
    </div>
  );
}
