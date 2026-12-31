import type { VaultChange, VaultInventory, VaultItem } from '@solomast/api-client';
import { useState } from 'react';
import { KeyIcon, StarIcon } from '../../../../../shared/components/icons/glyphs';
import { Button, IconButton } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { expiration, kinds, providers, scopeName } from '../catalog';
import { History, muted } from '../controls';
import { EntryDialog } from '../dialogs/entry-dialog';
import { PermissionDialog } from '../dialogs/permission-dialog';
import type { Vault } from '../use-vault';
import { EntryContents } from './entry-contents';

export function VaultDetail({
  vault,
  data,
  item,
}: {
  vault: Vault;
  data: VaultInventory;
  item: VaultItem;
}) {
  const [dialog, setDialog] = useState('');
  const [draft, setDraft] = useState<Record<string, string>>();
  const close = () => {
    setDialog('');
    setDraft(undefined);
  };
  const editContents = () => {
    if (!item.canView || item.provider) {
      setDialog('rotate');
      return;
    }
    void vault
      .reveal(item, (f) => {
        if (document.hidden) return;

        setDraft(f);
        setDialog('rotate');
      })
      .catch(vault.report);
  };
  const owner = item.ownerId === vault.userId;
  const change = (action: VaultChange['action']) =>
    void vault.change({ id: item.id, revision: item.revision, action }, close).catch(vault.report);
  const enabled = !item.disabled && !item.trashed;
  const confirms: Record<string, string> = {
    trash: '移入回收站',
    purge: '永久删除',
    disable: '停用条目',
  };
  return (
    <section className="min-w-0 space-y-5 p-5 text-[13px]">
      <header className="flex items-start gap-3">
        <span className="rounded-xl bg-[var(--sm-tint-indigo-bg)] p-2.5 text-[var(--sm-tint-indigo-fg)]">
          <KeyIcon size={20} />
        </span>
        <div className="min-w-0 flex-1">
          <h2 className="break-all text-[16px] font-semibold">{item.name}</h2>
          <p className={muted}>
            {kinds[item.kind]}
            {item.provider ? ` · ${providers[item.provider]}` : ''}
          </p>
        </div>
        {!item.trashed && item.canManage && (
          <IconButton
            label={item.favorite ? '取消收藏' : '收藏'}
            onClick={() => change('favorite')}
          >
            <StarIcon size={16} filled={item.favorite} />
          </IconButton>
        )}
      </header>
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2.5 break-all [&>dt]:text-[var(--sm-text-muted)]">
        <dt>范围</dt>
        <dd>{scopeName(item, data)}</dd>
        <dt>创建者</dt>
        <dd>{data.members.find((x) => x.id === item.ownerId)?.name ?? '已离开的成员'}</dd>
        {item.folder && (
          <>
            <dt>文件夹</dt>
            <dd>{item.folder}</dd>
          </>
        )}
        <dt>到期日</dt>
        <dd>
          {item.expires || '未设置'} {expiration(item)}
        </dd>
        <dt>最近修改</dt>
        <dd>{new Date(item.updated).toLocaleString('zh-CN', { hour12: false })}</dd>
        {(owner || item.canManage) && item.provider && (
          <>
            <dt>服务连接</dt>
            <dd>{item.usage.join('、') || '尚未使用'}</dd>
          </>
        )}
        {owner && item.grants.length > 0 && (
          <>
            <dt>已授权</dt>
            <dd>
              {item.grants
                .map((g) => data.members.find((m) => m.id === g.userId)?.name)
                .filter(Boolean)
                .join('、')}
            </dd>
          </>
        )}
      </dl>
      {enabled &&
        (item.canView ? (
          <EntryContents item={item} vault={vault} />
        ) : (
          <p className={muted}>
            {item.revealable ? '你没有查看原值的权限。' : '仅供连接使用，无法查看原值。'}
          </p>
        ))}
      {item.canManage && (
        <div className="flex flex-wrap gap-2">
          {item.trashed ? (
            owner && (
              <>
                <Button onClick={() => change('restore')}>恢复条目</Button>
                <Button variant="danger-outline" onClick={() => setDialog('purge')}>
                  永久删除
                </Button>
              </>
            )
          ) : (
            <>
              <Button variant="secondary" onClick={() => setDialog('edit')}>
                编辑信息
              </Button>
              {enabled && (
                <Button variant="secondary" disabled={vault.busy} onClick={editContents}>
                  {item.canView && !item.provider ? '编辑内容' : '更换内容'}
                </Button>
              )}
              {owner && item.scope !== 'personal' && (
                <Button variant="secondary" onClick={() => setDialog('grant')}>
                  成员权限
                </Button>
              )}
              <Button
                variant="ghost"
                onClick={() => (item.disabled ? change('enable') : setDialog('disable'))}
              >
                {item.disabled ? '恢复使用' : '停用'}
              </Button>
              <Button variant="ghost" onClick={() => setDialog('trash')}>
                移入回收站
              </Button>
            </>
          )}
        </div>
      )}
      <History history={item.history} />
      {(dialog === 'edit' || dialog === 'rotate') && (
        <EntryDialog
          vault={vault}
          data={data}
          item={item}
          initial={draft}
          rotate={dialog === 'rotate'}
          done={close}
          close={close}
        />
      )}
      {dialog === 'grant' && (
        <PermissionDialog vault={vault} data={data} item={item} close={close} />
      )}
      {confirms[dialog] && (
        <Modal
          open
          title={confirms[dialog] ?? ''}
          onClose={close}
          footer={
            <>
              <Button variant="secondary" onClick={close}>
                取消
              </Button>
              <Button
                variant="danger-outline"
                disabled={vault.busy || (dialog === 'trash' && item.usage.length > 0)}
                onClick={() => change(dialog as VaultChange['action'])}
              >
                {confirms[dialog]}
              </Button>
            </>
          }
        >
          <p className="text-[13px]">
            「{item.name}」
            {dialog === 'purge'
              ? '永久删除后无法恢复。'
              : dialog === 'trash'
                ? '移入回收站后无法使用，可由创建者恢复。'
                : '停用后无法查看或通过服务连接调用。'}
          </p>
          {item.usage.length > 0 && (
            <p className={muted}>
              服务连接为 {item.usage.join('、')}。{dialog === 'trash' ? '请先解除关联。' : ''}
            </p>
          )}
        </Modal>
      )}
    </section>
  );
}
