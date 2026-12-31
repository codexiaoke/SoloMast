import type { VaultInventory } from '@solomast/api-client';
import { type ReactNode, useState } from 'react';
import {
  ChevronIcon,
  FileTextIcon,
  GlobeIcon,
  KeyIcon,
  PlusIcon,
  TerminalIcon,
} from '../../../../../shared/components/icons/glyphs';
import { Button } from '../../../../../shared/components/ui/button';
import { kinds } from '../catalog';
import { muted } from '../controls';
import { EntryDialog } from '../dialogs/entry-dialog';
import type { Vault } from '../use-vault';
import { MachineKeys } from './governance-panels';
import { VaultBrowser } from './vault-browser';

interface Props {
  vault: Vault;
  data: VaultInventory;
  security: ReactNode;
}

export function VaultPanel({ vault, data, security }: Props) {
  const [machine, setMachine] = useState(false);
  const [creating, setCreating] = useState('');
  const [selected, setSelected] = useState('');
  const [filter, setFilter] = useState('all');
  const [search, setSearch] = useState('');
  const close = () => setCreating('');
  function navigate(next: string, id = '') {
    setFilter(next);
    setSelected(id);
    setSearch('');
  }
  return (
    <div className="@container flex h-full min-w-0 flex-col">
      <h1 className="sr-only">密钥管理</h1>
      <header className="flex shrink-0 flex-wrap items-center justify-between gap-x-4 border-b border-[var(--sm-hairline)] px-3 @min-[560px]:px-6">
        <nav aria-label="密钥管理" className="flex gap-4 @min-[560px]:gap-5">
          {['保险库', '模型与 Git 密钥'].map((label, i) => (
            <button
              type="button"
              key={label}
              aria-pressed={machine === (i === 1)}
              onClick={() => setMachine(i === 1)}
              className="-mb-px flex h-14 cursor-pointer items-center border-b-2 border-transparent text-[13px] font-medium text-[var(--sm-text-muted)] hover:text-[var(--sm-text)] aria-pressed:border-[var(--sm-accent-solid)] aria-pressed:font-semibold aria-pressed:text-[var(--sm-text)]"
            >
              {label}
            </button>
          ))}
        </nav>
        <div className="flex items-center gap-1 @min-[560px]:gap-2">
          {security}
          <Button
            className="@max-[360px]:size-8 @max-[360px]:px-0"
            aria-label={machine ? '新建密钥' : '新建条目'}
            onClick={() => setCreating(machine ? 'machine' : 'login')}
          >
            <PlusIcon size={14} />
            <span className="@max-[360px]:hidden">{machine ? '新建密钥' : '新建条目'}</span>
          </Button>
        </div>
      </header>
      {machine ? (
        <MachineKeys vault={vault} create={creating === 'machine'} close={close} />
      ) : (
        <>
          {data.entries.length === 0 ? (
            <FirstEntry create={setCreating} />
          ) : (
            <VaultBrowser
              vault={vault}
              data={data}
              filter={filter}
              search={search}
              selected={selected}
              onFilter={navigate}
              onSearch={(query) => {
                setSearch(query);
                setSelected('');
              }}
              onSelect={setSelected}
            />
          )}
          {creating && (
            <EntryDialog
              data={data}
              vault={vault}
              initialKind={creating}
              close={close}
              done={(id) => {
                navigate('all', id);
                close();
              }}
            />
          )}
        </>
      )}
    </div>
  );
}

const shortcuts = [
  {
    kind: 'login',
    icon: GlobeIcon,
    hint: '网站或应用的用户名和密码',
    color: 'bg-[var(--sm-tint-indigo-bg)] text-[var(--sm-tint-indigo-fg)]',
  },
  {
    kind: 'api',
    icon: KeyIcon,
    hint: '用于访问第三方服务',
    color: 'bg-[var(--sm-tint-amber-bg)] text-[var(--sm-tint-amber-fg)]',
  },
  {
    kind: 'ssh',
    icon: TerminalIcon,
    hint: '私钥和解锁口令',
    color: 'bg-[var(--sm-tint-emerald-bg)] text-[var(--sm-tint-emerald-fg)]',
  },
  {
    kind: 'note',
    icon: FileTextIcon,
    hint: '恢复码等私密信息',
    color: 'bg-[var(--sm-tint-cyan-bg)] text-[var(--sm-tint-cyan-fg)]',
  },
];

function FirstEntry({ create }: { create: (kind: string) => void }) {
  return (
    <section className="flex min-h-0 flex-1 flex-col overflow-y-auto px-5">
      <div className="mx-auto my-auto w-full max-w-[386px] pt-6 pb-[clamp(24px,8vh,90px)]">
        <svg
          viewBox="0 0 64 60"
          aria-hidden="true"
          className="mx-auto mb-4 w-16 text-[var(--sm-tint-indigo-fg)]"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.8"
          strokeLinecap="round"
        >
          <path d="M16 49v5m32-5v5" strokeWidth="4" />
          <rect x="7" y="5" width="50" height="46" rx="9" fill="var(--sm-tint-indigo-bg)" />
          <rect x="13" y="11" width="38" height="34" rx="5" strokeOpacity=".46" />
          <path d="M13 19v5m0 8v5M45 24v8" strokeWidth="2.8" />
          <circle cx="29" cy="28" r="9" fill="var(--sm-tint-indigo-bg)" />
          <path d="m29 28 3.5-4M29 16v1m0 22v1M17 28h1m22 0h1" />
          <circle cx="29" cy="28" r="1.5" fill="currentColor" />
        </svg>
        <h2 className="mb-5 text-center text-[18px] font-semibold">添加第一个条目</h2>
        <div className="divide-y divide-[var(--sm-hairline)] overflow-hidden rounded-xl border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)]">
          {shortcuts.map(({ kind, icon: Icon, hint, color }) => (
            <button
              key={kind}
              type="button"
              aria-label={kinds[kind]}
              onClick={() => create(kind)}
              className="group flex w-full cursor-pointer items-center gap-3 px-4 py-3 text-left hover:bg-[var(--sm-bg-hover)] focus-visible:outline-offset-[-3px]"
            >
              <span className={`grid size-9 shrink-0 place-items-center rounded-lg ${color}`}>
                <Icon size={18} />
              </span>
              <span className="min-w-0 flex-1">
                <span className="block text-[13px] font-medium">{kinds[kind]}</span>
                <span className={muted}>{hint}</span>
              </span>
              <ChevronIcon
                direction="right"
                size={14}
                className="text-[var(--sm-text-muted)] group-hover:text-[var(--sm-text)]"
              />
            </button>
          ))}
        </div>
      </div>
    </section>
  );
}
