import { listSecrets } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import type { Dispatch, SetStateAction } from 'react';
import { z } from 'zod';
import { useApiClient } from '../../../core/api-context';
import { useWorkspace } from '../../../core/workspace-context';
import { PopoverSelect } from '../../../shared/components/ui/popover-select';
import { Field } from './action';

export const httpsUrl = z
  .string()
  .max(4096)
  .url()
  .refine((value) => {
    const u = URL.parse(value);
    return (
      value.startsWith('https://') && !!u && !u.username && !u.password && !value.includes('#')
    );
  });
export const remoteUrl = z.string().refine((value) => {
  if (value.length > 4096 || /[?#\\\s]/.test(value)) return false;
  if (httpsUrl.safeParse(value).success) return true;
  if (value.startsWith('ssh://')) {
    const u = URL.parse(value);
    return !!u?.hostname && !u.password && u.pathname.length > 1;
  }
  return /^[\w.-]+@(?:[\w.-]+|\[[\da-fA-F:]+\]):.+/.test(value) && !value.includes('://');
});

export function SecretPicker({
  value,
  set,
  signing = false,
  protocol,
}: {
  value: string;
  set: (id: string) => void;
  signing?: boolean;
  protocol?: 'SSH' | 'HTTPS';
}) {
  const { workspace, user } = useWorkspace();
  const client = useApiClient();
  const list = useQuery({
    queryKey: [workspace.id, 'repos', 'secrets', user?.id],
    queryFn: ({ signal }) =>
      listSecrets({
        client,
        signal,
        path: { workspaceId: workspace.id },
        query: { kind: 'generic' },
      }),
  });
  const choices = (list.data?.items ?? [])
    .filter(
      (s) =>
        s.kind === 'generic' &&
        s.workspaceId === workspace.id &&
        (s.scope === 'personal' ? s.ownerUserId === user?.id : signing),
    )
    .map((s) => ({
      id: s.id,
      label: s.name,
      description: s.scope === 'personal' ? '个人' : '共享',
    }));
  if (value && !choices.some((s) => s.id === value))
    choices.unshift({ id: value, label: '保留当前密钥', description: '不可见或已失效' });
  const label = signing ? '签名密钥' : `${protocol} 认证密钥`;
  return (
    <div className="space-y-1">
      <span className="repo-sub">
        {label} · {signing ? '仅可使用通用密钥' : '仅可使用本人的个人通用密钥'}
      </span>
      <PopoverSelect
        fullWidth
        ariaLabel={label}
        value={value}
        onChange={set}
        options={[{ id: '', label: '不使用密钥' }, ...choices]}
      />
      {list.error && <p className="repo-error">无法读取密钥列表</p>}
    </div>
  );
}
export interface AuthFields {
  secretId: string;
  authUsername: string;
  sshHostFingerprint: string;
  sshKnownHost: string;
}
export const emptyAuth: AuthFields = {
  secretId: '',
  authUsername: '',
  sshHostFingerprint: '',
  sshKnownHost: '',
};
export function credentials(url: string, auth: AuthFields) {
  const secretId = auth.secretId || undefined;
  return url.startsWith('https://')
    ? { secretId, authUsername: secretId ? auth.authUsername.trim() || undefined : undefined }
    : {
        secretId,
        sshHostFingerprint: auth.sshHostFingerprint.trim() || undefined,
        sshKnownHost: auth.sshKnownHost.trim() || undefined,
      };
}
export function RemoteAuth({
  urls,
  auth,
  set,
}: {
  urls: string[];
  auth: AuthFields;
  set: Dispatch<SetStateAction<AuthFields>>;
}) {
  const ssh = urls.some((url) => url && !url.startsWith('https://'));
  const field = (key: keyof AuthFields) => (value: string) =>
    set((current) => ({ ...current, [key]: value }));
  return (
    <>
      <SecretPicker
        protocol={ssh ? 'SSH' : 'HTTPS'}
        value={auth.secretId}
        set={field('secretId')}
      />
      {auth.secretId && urls.some((url) => url.startsWith('https://')) && (
        <Field
          label="HTTPS 用户名"
          value={auth.authUsername}
          set={field('authUsername')}
          hint="默认 git"
        />
      )}
      {ssh && (
        <>
          <p className="repo-sub">
            SSH 需要私钥和已核实的主机指纹或 known_hosts 记录。不同主机请分批提交。
          </p>
          <Field
            label="SSH 主机指纹"
            hint="SHA256:…"
            value={auth.sshHostFingerprint}
            set={field('sshHostFingerprint')}
          />
          <Field label="known_hosts 记录" value={auth.sshKnownHost} set={field('sshKnownHost')} />
        </>
      )}
    </>
  );
}
export function needsSshAuth(url: string, auth: AuthFields) {
  return (
    !url.startsWith('https://') &&
    (!auth.secretId || (!auth.sshKnownHost.trim() && !auth.sshHostFingerprint.trim()))
  );
}
