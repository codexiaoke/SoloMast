import type { VaultGrant, VaultInventory, VaultItem } from '@solomast/api-client';
import { useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { muted } from '../controls';
import { type Vault, vaultError } from '../use-vault';

export function PermissionDialog({
  item,
  data,
  vault,
  close,
}: {
  item: VaultItem;
  data: VaultInventory;
  vault: Vault;
  close: () => void;
}) {
  const members = data.members.filter((m) => m.id !== item.ownerId);
  const [rights, setRights] = useState<VaultGrant[]>(() =>
    members.map(
      (m) =>
        item.grants.find((g) => g.userId === m.id) ?? {
          userId: m.id,
          use: false,
          view: false,
          manage: false,
        },
    ),
  );
  const [error, setError] = useState('');
  const save = () =>
    void vault
      .change(
        {
          action: 'grant',
          id: item.id,
          revision: item.revision,
          grants: rights.filter((g) => g.view || g.manage || g.use),
        },
        close,
      )
      .catch((e) => setError(vaultError(e)));
  return (
    <Modal
      open
      title="成员权限"
      subtitle={item.name}
      onClose={close}
      footer={
        <>
          <Button variant="secondary" onClick={close}>
            取消
          </Button>
          <Button disabled={vault.busy || !members.length} onClick={save}>
            保存权限
          </Button>
        </>
      }
    >
      <div className="space-y-4 text-[13px]">
        <p className={muted}>
          查看允许读取原值。使用允许通过指定服务连接调用。管理允许更换内容、停用和移入回收站。只有创建者能授权和永久删除。
        </p>
        {!members.length && <div>当前工作空间没有其他成员。</div>}
        {rights.map((g) => (
          <div key={g.userId} className="flex flex-wrap items-center gap-4">
            <span className="mr-auto">{members.find((m) => m.id === g.userId)?.name}</span>
            {(['view', 'use', 'manage'] as const).map((k) => (
              <label className="flex items-center gap-2" key={k}>
                <input
                  type="checkbox"
                  checked={g[k]}
                  disabled={(k === 'view' && !item.revealable) || (k === 'use' && !item.provider)}
                  onChange={(e) =>
                    setRights(
                      rights.map((r) =>
                        r.userId === g.userId ? { ...r, [k]: e.target.checked } : r,
                      ),
                    )
                  }
                />
                {{ view: '查看', use: '使用', manage: '管理' }[k]}
              </label>
            ))}
          </div>
        ))}
        {error && <p role="alert">{error}</p>}
      </div>
    </Modal>
  );
}
