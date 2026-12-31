import { useState } from 'react';

import { Button } from '../../../../../shared/components/ui/button';
import { cn } from '../../../../../shared/lib/cn';

const SEC_INPUT_CLS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] transition-colors hover:border-[var(--sm-border-hover)] focus:border-[var(--sm-focus-ring)] focus:outline-none';

export interface PasswordCardProps {
  pending: boolean;
  onSubmit: (
    currentPassword: string,
    newPassword: string,
    revokeOtherSessions: boolean,
  ) => Promise<void>;
}

/** Password rotation form with optional revocation of other active device sessions. */
export function PasswordCard({ pending, onSubmit }: PasswordCardProps) {
  const [curPass, setCurPass] = useState('');
  const [newPass, setNewPass] = useState('');
  const [confirmPass, setConfirmPass] = useState('');
  const [revokeOthers, setRevokeOthers] = useState(true);
  const [errorText, setErrorText] = useState('');

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setErrorText('');
    if (newPass !== confirmPass) {
      setErrorText('两次输入的新密码不一致。');
      return;
    }
    try {
      await onSubmit(curPass, newPass, revokeOthers);
      setCurPass('');
      setNewPass('');
      setConfirmPass('');
    } catch (err) {
      const msg =
        err && typeof err === 'object' && 'message' in err && typeof err.message === 'string'
          ? err.message
          : '修改密码失败，请核对当前密码';
      setErrorText(msg);
    }
  };

  return (
    <section className="space-y-4 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-card)] p-4">
      <div>
        <h2 className="text-[14px] font-semibold text-[var(--sm-text)]">修改登录密码</h2>
        <p className="mt-0.5 text-[12px] text-[var(--sm-text-muted)]">
          密码采用 Argon2id 存储，修改后会写入安全审计日志并推送安全提醒。
        </p>
      </div>

      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-3">
        <input
          type="password"
          required
          value={curPass}
          onChange={(e) => setCurPass(e.target.value)}
          placeholder="当前密码"
          aria-label="当前密码"
          className={SEC_INPUT_CLS}
        />
        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
          <input
            type="password"
            required
            minLength={8}
            value={newPass}
            onChange={(e) => setNewPass(e.target.value)}
            placeholder="新密码（至少 8 位）"
            aria-label="新密码"
            className={SEC_INPUT_CLS}
          />
          <input
            type="password"
            required
            minLength={8}
            value={confirmPass}
            onChange={(e) => setConfirmPass(e.target.value)}
            placeholder="确认新密码"
            aria-label="确认新密码"
            className={SEC_INPUT_CLS}
          />
        </div>

        <button
          type="button"
          role="switch"
          aria-checked={revokeOthers}
          onClick={() => setRevokeOthers((prev) => !prev)}
          className="flex w-full cursor-pointer items-center justify-between gap-3 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-left text-[12.5px] text-[var(--sm-text)]"
        >
          <span>修改后自动下线其他设备的登录会话</span>
          <span
            aria-hidden="true"
            className={cn(
              'relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border transition-colors',
              revokeOthers
                ? 'border-[var(--sm-tint-indigo-border)] bg-[var(--sm-tint-indigo-fg)]'
                : 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)]',
            )}
          >
            <span
              className={cn(
                'inline-block size-3.5 rounded-full bg-white shadow-sm transition-transform',
                revokeOthers ? 'translate-x-[18px]' : 'translate-x-[2px]',
              )}
            />
          </span>
        </button>

        {errorText ? (
          <p className="text-[12px] text-[var(--sm-tint-coral-fg)]">{errorText}</p>
        ) : null}

        <Button type="submit" disabled={pending || !curPass || newPass.length < 8}>
          {pending ? '保存中…' : '更新登录密码'}
        </Button>
      </form>
    </section>
  );
}
