import type { VaultInventory } from '@solomast/api-client';
import { useState } from 'react';
import { useWorkspace } from '../../../../../core/workspace-context';
import {
  ClockIcon,
  FolderIcon,
  KeyIcon,
  LayersIcon,
  SearchIcon,
  StarIcon,
} from '../../../../../shared/components/icons/glyphs';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { useCreateSecret, useDeleteSecret, useSecretsList } from '../../../api/use-settings';
import { expiration, kinds, scopeName, scopes } from '../catalog';
import { inputClass, muted, surface } from '../controls';
import { CreateSecretDialog } from '../dialogs/create-secret-dialog';
import { EntryDialog } from '../dialogs/entry-dialog';
import type { Vault } from '../use-vault';
import { SecretsPanel } from './governance-panels';
import { VaultDetail } from './vault-detail';

export interface PanelProps {
  vault: Vault;
  data: VaultInventory;
  adding: boolean;
  close: () => void;
}

export function VaultPanel({ vault, data, adding, close }: PanelProps) {
  const [filter, setFilter] = useState('all');
  const [search, setSearch] = useState('');
  const [selected, setSelected] = useState('');
  const active = data.entries.filter((i) => !i.trashed);
  const folders = [...new Set(active.map((i) => i.folder).filter(Boolean))];
  const filtered = data.entries
    .filter((i) => {
      if (filter === 'trash') return i.trashed;
      if (i.trashed) return false;
      return (
        filter === 'all' ||
        filter === 'recent' ||
        filter === i.scope ||
        filter === i.kind ||
        filter === `folder:${i.folder}` ||
        (filter === 'favorite' && i.favorite)
      );
    })
    .filter((i) =>
      [i.name, i.folder, kinds[i.kind], scopeName(i, data)]
        .join(' ')
        .toLowerCase()
        .includes(search.trim().toLowerCase()),
    );
  if (filter === 'recent')
    filtered.sort(
      (a, b) =>
        Date.parse(b.history[0]?.time ?? b.updated) - Date.parse(a.history[0]?.time ?? a.updated),
    );
  const item = filtered.find((i) => i.id === selected) ?? filtered[0];
  function menu(id: string, label: string, Icon = KeyIcon) {
    return (
      <button
        type="button"
        key={id}
        aria-pressed={id === filter}
        className="flex min-h-8 shrink-0 items-center gap-2 rounded-md px-2.5 text-left text-[12.5px] text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] aria-pressed:bg-[var(--sm-bg-selected)] aria-pressed:font-medium aria-pressed:text-[var(--sm-text)] lg:w-full"
        onClick={() => {
          setFilter(id);
          setSelected('');
          setSearch('');
        }}
      >
        <Icon size={14} />
        <span className="max-w-40 truncate">{label}</span>
      </button>
    );
  }
  return (
    <>
      <div className={`${surface} grid min-w-0 overflow-hidden lg:grid-cols-[180px_minmax(0,1fr)]`}>
        <nav
          aria-label="保险库筛选"
          className="flex gap-1 overflow-x-auto border-[var(--sm-hairline)] border-b bg-[var(--sm-bg-well)] p-2.5 lg:block lg:border-r lg:border-b-0"
        >
          {menu('all', '全部条目', LayersIcon)}
          {menu('favorite', '收藏', StarIcon)}
          {menu('recent', '最近活动', ClockIcon)}
          <h3 className="mx-2 mt-5 mb-1 hidden text-[11px] text-[var(--sm-text-muted)] lg:block">
            保险库
          </h3>
          {Object.entries(scopes).map(([k, n]) => menu(k, n, FolderIcon))}
          {folders.map((f) => menu(`folder:${f}`, f, FolderIcon))}
          <h3 className="mx-2 mt-5 mb-1 hidden text-[11px] text-[var(--sm-text-muted)] lg:block">
            分类
          </h3>
          {Object.entries(kinds)
            .filter(([k]) => active.some((i) => i.kind === k))
            .map(([k, n]) => menu(k, n))}
          {menu('trash', '回收站', FolderIcon)}
          <div className="my-3 hidden border-[var(--sm-hairline)] border-t lg:block" />
          {menu('system', '模型与 Git 密钥')}
        </nav>
        {filter === 'system' ? (
          <MachineKeys vault={vault} />
        ) : (
          <div className="grid min-w-0 md:grid-cols-[minmax(235px,40%)_minmax(0,1fr)]">
            <section className="min-w-0 border-[var(--sm-hairline)] border-b md:border-r md:border-b-0">
              <div className="relative mx-3 my-3">
                <span className="absolute top-2.5 left-3 text-[var(--sm-text-muted)]">
                  <SearchIcon size={15} />
                </span>
                <input
                  aria-label="搜索保险库"
                  placeholder="搜索条目、文件夹或项目"
                  className={`${inputClass} mt-0! pl-9!`}
                  type="search"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                />
              </div>
              <div className={`${muted} px-4 pb-1`}>{filtered.length} 个条目</div>
              <div className="max-h-[32vh] space-y-1 overflow-y-auto p-2 md:max-h-[calc(100dvh-290px)]">
                {filtered.map((i) => (
                  <button
                    type="button"
                    key={i.id}
                    aria-pressed={item?.id === i.id}
                    onClick={() => setSelected(i.id)}
                    className="flex w-full items-center gap-2.5 rounded-lg p-3 text-left text-[13px] hover:bg-[var(--sm-bg-hover)] aria-pressed:bg-[var(--sm-bg-selected)]"
                  >
                    <span className="min-w-0 flex-1">
                      <span className="block truncate font-medium">{i.name}</span>
                      <span className={`${muted} block truncate`}>
                        {kinds[i.kind]} · {scopeName(i, data)}
                      </span>
                    </span>
                    {i.favorite && <StarIcon size={14} filled />}
                    {(i.disabled || expiration(i)) && (
                      <span className="text-[11px] text-[var(--sm-tint-amber-fg)]">
                        {i.disabled ? '已停用' : expiration(i)}
                      </span>
                    )}
                  </button>
                ))}
              </div>
            </section>
            {item ? (
              <VaultDetail
                key={`${item.id}:${item.revision}`}
                item={item}
                vault={vault}
                data={data}
              />
            ) : (
              <div className="flex min-h-64 flex-col items-center justify-center gap-3 px-4 text-center text-[var(--sm-text-muted)]">
                <KeyIcon size={26} />
                <p className="text-[13px]">
                  {search
                    ? '没有匹配的条目'
                    : filter === 'trash'
                      ? '回收站为空'
                      : filter === 'all'
                        ? '新建条目，保存密码、凭证或安全笔记。'
                        : '这里还没有条目'}
                </p>
              </div>
            )}
          </div>
        )}
      </div>
      {adding && (
        <EntryDialog
          data={data}
          vault={vault}
          close={close}
          done={(id) => {
            setFilter('all');
            setSearch('');
            setSelected(id);
            close();
          }}
        />
      )}
    </>
  );
}
function MachineKeys({ vault }: { vault: Vault }) {
  const { workspace } = useWorkspace();
  const [create, setCreate] = useState(false);
  const [deleting, setDeleting] = useState('');
  const list = useSecretsList(workspace.id);
  const add = useCreateSecret(workspace.id);
  const remove = useDeleteSecret(workspace.id);
  return (
    <div className="min-w-0 p-4">
      <SecretsPanel
        userId={vault.userId}
        secrets={list.data ?? []}
        loadingSecrets={list.isLoading}
        deletingSecretId={remove.isPending ? deleting : null}
        onOpenCreateSecret={() => setCreate(true)}
        onDeleteSecret={(id) => setDeleting(id)}
      />
      {create && (
        <CreateSecretDialog
          open
          submitting={add.isPending}
          onClose={() => setCreate(false)}
          onSubmit={(body) =>
            add.mutate(body, {
              onSuccess: () => setCreate(false),
              onError: vault.report,
              onSettled: () => add.reset(),
            })
          }
        />
      )}
      {deleting && (
        <Modal
          open
          title="删除密钥"
          onClose={() => setDeleting('')}
          footer={
            <>
              <Button variant="secondary" onClick={() => setDeleting('')}>
                取消
              </Button>
              <Button
                variant="danger-outline"
                onClick={() =>
                  remove.mutate(deleting, {
                    onSuccess: () => setDeleting(''),
                    onError: vault.report,
                  })
                }
              >
                确认删除
              </Button>
            </>
          }
        >
          删除「{list.data?.find((i) => i.id === deleting)?.name}」后无法恢复，使用该密钥的 Git
          任务可能中断。
        </Modal>
      )}
    </div>
  );
}
