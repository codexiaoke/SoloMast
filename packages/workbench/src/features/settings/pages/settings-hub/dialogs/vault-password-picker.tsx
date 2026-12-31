import type { VaultItem } from '@solomast/api-client';
import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { KeyIcon, LockIcon, SearchIcon } from '../../../../../shared/components/icons/glyphs';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { kinds, scopes } from '../catalog';
import { muted } from '../controls';
import { useVault, vaultError } from '../use-vault';
import { PasswordForm } from './password-form';

function availablePasswords(items: VaultItem[], owner: string | undefined, search: string) {
  const query = search.trim().toLowerCase();
  const today = new Date().toISOString().slice(0, 10);
  return items.filter(
    (item) =>
      item.ownerId === owner &&
      !item.disabled &&
      !item.trashed &&
      item.revealable &&
      item.canView &&
      !item.provider &&
      !item.projectId &&
      !item.environment &&
      ['personal', 'workspace'].includes(item.scope) &&
      ['login', 'database', 'generic', 'token', 'api'].includes(item.kind) &&
      (!item.expires || item.expires >= today) &&
      [item.name, item.folder, kinds[item.kind], scopes[item.scope]].some((v) =>
        v?.toLowerCase().includes(query),
      ),
  );
}

interface PickerProps {
  label: string;
  onClose: () => void;
  onFill: (value: string, name: string) => boolean;
  onGenerate?: () => void;
}

/** VaultPasswordPicker keeps selection and unlocking inside the vault's existing session boundary. */
export function VaultPasswordPicker({ label, onClose, onFill, onGenerate }: PickerProps) {
  const vault = useVault(false);
  const { data, error, isPending, refetch } = vault.inventory;
  const [query, setQuery] = useState('');
  const [problem, setProblem] = useState('');
  const body = useRef<HTMLDivElement>(null);
  const locked = data?.session.configured && !vault.unlocked;
  const entries =
    vault.unlocked && data ? availablePasswords(data.entries, vault.userId, query) : [];

  // The native dialog opens before the inventory resolves. Focus the new input after each transition.
  useEffect(() => {
    if (!isPending && !error)
      body.current
        ?.querySelector<HTMLInputElement>(locked ? 'input[type=password]' : 'input[type=search]')
        ?.focus();
  }, [isPending, error, locked]);

  function choose(item: VaultItem) {
    setProblem('');
    void vault
      .reveal(item, (fields) => {
        const value = fields.password ?? fields.value ?? fields.token;
        if (!value || !onFill(value, item.name)) {
          setProblem('这条凭证不符合密码要求，请选择其他条目。');
          return;
        }
        onClose();
      })
      .catch((e) => setProblem(vaultError(e)));
  }

  return createPortal(
    <Modal
      open
      title="从保险库填入"
      className="[--sm-modal-width:456px]"
      footer={
        data && !error && !locked && !entries.length && !query.trim() ? (
          <>
            <Button variant="ghost" onClick={onClose}>
              返回填写
            </Button>
            {onGenerate && (
              <Button
                onClick={() => {
                  onGenerate();
                  onClose();
                }}
              >
                随机生成密码
              </Button>
            )}
          </>
        ) : undefined
      }
      subtitle={`填入「${label}」后，保险库的后续修改不会同步到此应用。`}
      onClose={() => {
        if (!vault.busy) onClose();
      }}
    >
      <div ref={body} className="space-y-3 text-[13px]">
        {isPending ? (
          <p role="status" className={muted}>
            正在读取保险库…
          </p>
        ) : error || !data ? (
          <div className="flex items-center justify-between gap-2">
            <p role="alert">{vaultError(error)}</p>
            <Button variant="secondary" onClick={() => void refetch()}>
              重试
            </Button>
          </div>
        ) : !data.session.configured ? (
          <p className={muted}>尚未设置保险库。你可以在「设置 → 密钥管理」中添加凭证。</p>
        ) : locked ? (
          <>
            <p className="flex items-center gap-2 font-medium">
              <LockIcon size={15} />
              保险库已锁定
            </p>
            <PasswordForm vault={vault} mode="unlock" />
          </>
        ) : (
          <>
            <div className="sm-input-shell flex h-10 items-center gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[var(--sm-text-muted)]">
              <SearchIcon size={15} />
              <input
                type="search"
                value={query}
                onChange={(e) => {
                  setQuery(e.target.value);
                  setProblem('');
                }}
                aria-label="搜索保险库"
                placeholder="搜索名称、文件夹或凭证类型"
                className="min-w-0 flex-1 bg-transparent text-[var(--sm-text)]"
                autoComplete="off"
              />
            </div>
            {problem && (
              <p role="alert" className="text-xs text-[var(--sm-tint-coral-fg)]">
                {problem}
              </p>
            )}
            {entries.length ? (
              <div className="max-h-[40dvh] space-y-0.5 overflow-y-auto">
                {entries.map((item) => (
                  <button
                    key={item.id}
                    type="button"
                    disabled={vault.busy}
                    className="flex w-full cursor-pointer items-center gap-3 rounded-lg px-2 py-2.5 text-left hover:bg-[var(--sm-bg-hover)] focus-visible:-outline-offset-2 disabled:opacity-50"
                    aria-label={`填入 ${item.name}`}
                    onClick={() => choose(item)}
                  >
                    <KeyIcon className="shrink-0 text-[var(--sm-text-muted)]" />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate font-medium">{item.name}</span>
                      <span className={`${muted} block truncate`}>
                        {[scopes[item.scope], item.folder, kinds[item.kind]]
                          .filter(Boolean)
                          .join(' · ')}
                      </span>
                    </span>
                    <span className="text-xs text-[var(--sm-tint-indigo-fg)]">填入</span>
                  </button>
                ))}
              </div>
            ) : (
              <p className={`${muted} py-4 text-center`}>
                {query.trim() ? '没有匹配的凭证' : '没有可填入的个人或工作空间凭证。'}
              </p>
            )}
          </>
        )}
      </div>
    </Modal>,
    document.body,
  );
}
