import { useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { inputClass } from '../controls';
import { type Vault, vaultError } from '../use-vault';

export function PasswordForm({
  vault,
  mode,
  done,
}: {
  vault: Vault;
  mode: 'setup' | 'unlock' | 'change';
  done?: () => void;
}) {
  const [error, setError] = useState('');
  const unlock = mode === 'unlock';
  const first = mode === 'setup';
  return (
    <form
      className="space-y-4"
      autoComplete="off"
      onSubmit={(event) => {
        event.preventDefault();
        const values = new FormData(event.currentTarget);
        const password = String(values.get('password'));
        if (!unlock && password !== values.get('repeat')) {
          setError('两次输入的密码不一致。');
          return;
        }
        const current = String(values.get('current') ?? '');
        setError('');
        void vault
          .session({
            action: mode,
            password,
            ...(first ? { loginPassword: current } : unlock ? {} : { currentPassword: current }),
          })
          .then(done)
          .catch((e) => setError(vaultError(e)));
      }}
    >
      {!unlock && (
        <label className="block text-[13px]">
          {first ? '面板登录密码' : '当前保险库密码'}
          <input
            className={inputClass}
            name="current"
            type="password"
            autoComplete="current-password"
            required
          />
        </label>
      )}
      <label className="block text-[13px]">
        {unlock ? '保险库密码' : '新保险库密码'}
        <input
          className={inputClass}
          type="password"
          name="password"
          placeholder={unlock ? '输入保险库密码' : '至少 10 个字符，与登录密码不同'}
          minLength={10}
          maxLength={128}
          autoComplete="new-password"
          required
        />
      </label>
      {!unlock && (
        <label className="block text-[13px]">
          确认保险库密码
          <input
            className={inputClass}
            type="password"
            name="repeat"
            autoComplete="new-password"
            required
          />
        </label>
      )}
      {error && (
        <p role="alert" className="text-xs text-[var(--sm-tint-coral-fg)]">
          {error}
        </p>
      )}
      <Button className="mt-1 h-9 w-full" type="submit" disabled={vault.busy}>
        {vault.busy ? '正在验证…' : unlock ? '解锁' : first ? '设置并解锁' : '保存新密码'}
      </Button>
    </form>
  );
}
