import { createGitCredential, listGitCredentials, revokeGitCredential } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Button } from '../../../../shared/components/ui/button';
import { Modal } from '../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { useRepoAction } from '../../api/management';
import { ActionModal, Confirm, Field } from '../../components/action';
import { Copy, Pending } from '../../components/common';
import { useMemberRepo } from '../../components/repository';

type Kind = 'ssh' | 'token';
export function Credentials() {
  const { client, scope: path, reader, isAdmin, repo } = useMemberRepo();
  const [show, set] = useState<Kind>();
  const list = useQuery({
    queryKey: [...reader.key, 'credentials'],
    queryFn: ({ signal }) => listGitCredentials({ client, path, signal }),
  });
  return (
    <section className="repo-card space-y-3">
      <div className="repo-bar">
        <h2 className="mr-auto">访问凭证</h2>
        {!repo.archivedAt && repo.state === 'ready' && (
          <>
            <Button variant="secondary" onClick={() => set('ssh')}>
              登记 SSH 公钥
            </Button>
            <Button onClick={() => set('token')}>签发 HTTPS 令牌</Button>
          </>
        )}
      </div>
      <p className="repo-sub">
        {isAdmin ? '管理员可见本仓库的未撤销凭证。' : '仅显示你的未撤销凭证。'}
        撤销后立即失效并从列表移除。
      </p>
      {!list.data ? (
        <Pending error={list.error} />
      ) : list.data.items.length ? (
        list.data.items.map((c) => (
          <div className="repo-row space-y-1" key={c.id}>
            <div className="repo-bar">
              <strong>{c.kind === 'ssh' ? 'SSH 公钥' : 'HTTPS 令牌'}</strong>
              {c.writable ? '读写' : '只读'}
              <span className="repo-sub mr-auto">
                {new Date(c.expiresAt).toLocaleString('zh-CN')}{' '}
                {Date.parse(c.expiresAt) <= Date.now() ? '已过期' : '到期'}
              </span>
              <Confirm
                label="撤销凭证"
                run={() => revokeGitCredential({ client, path: { ...path, credentialId: c.id } })}
              >
                撤销 {c.sshFingerprint || c.id} 后，使用它的客户端将无法再连接。
              </Confirm>
            </div>
            <p className="repo-sub sm-mono">{c.sshFingerprint || c.id}</p>
          </div>
        ))
      ) : (
        <p className="repo-sub">暂无未撤销凭证</p>
      )}
      {show && <Issue kind={show} close={() => set(undefined)} />}
    </section>
  );
}

function Issue({ kind, close }: { kind: Kind; close: () => void }) {
  const { client, scope: path, writable } = useMemberRepo();
  const [token, reveal] = useState('');
  const [key, setKey] = useState('');
  const [access, set] = useState('read');
  const [days, select] = useState('30');
  const ssh = kind === 'ssh';
  const action = useRepoAction(path, async () => {
    const issued = await createGitCredential({
      client,
      path,
      body: {
        kind,
        publicKey: ssh ? key.trim() : undefined,
        writable: access === 'write' && writable,
        expiresInHours: Number(days) * 24,
      },
    });
    // Keep plaintext only in this mounted dialog, never in mutation results or query caches.
    if (issued.token) reveal(issued.token);
    else close();
  });
  if (token)
    return (
      <Modal open title="保存 HTTPS 令牌" onClose={close}>
        <div className="repo-stack">
          <p>令牌仅显示一次，关闭后无法再次查看。</p>
          <code className="sm-mono repo-well select-all break-all">{token}</code>
          <Copy text={token} label="复制令牌" />
          <Button onClick={close}>已保存，关闭</Button>
        </div>
      </Modal>
    );
  return (
    <ActionModal
      title={ssh ? '登记 SSH 公钥' : '签发 HTTPS 令牌'}
      close={close}
      action={action}
      disabled={ssh && !key.trim()}
      submit={ssh ? '登记' : '签发'}
    >
      {ssh && (
        <Field multi label="SSH 公钥" hint="ssh-ed25519 …" value={key} set={setKey} limit={16384} />
      )}
      <PopoverSelect
        fullWidth
        ariaLabel="权限范围"
        prefixLabel="权限"
        value={writable ? access : 'read'}
        onChange={set}
        options={[
          { id: 'read', label: '只读' },
          ...(writable ? [{ id: 'write', label: '读写' }] : []),
        ]}
      />
      <PopoverSelect
        fullWidth
        ariaLabel="有效期"
        prefixLabel="有效期"
        value={days}
        onChange={select}
        options={['1', '7', '30', '90', '180', '365'].map((id) => ({ id, label: `${id} 天` }))}
      />
    </ActionModal>
  );
}
