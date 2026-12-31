import { useEffect, useRef, useState } from 'react';

import { cn } from '../../lib/cn';
import { ChevronIcon, UsersIcon } from '../icons/glyphs';

export interface SwitcherWorkspaceItem {
  id: string;
  name: string;
  kind: 'personal' | 'team';
  role: 'owner' | 'admin' | 'member';
}

export interface WorkspaceSwitcherProps {
  workspaces: readonly SwitcherWorkspaceItem[];
  activeWorkspaceId: string;
  fallbackName: string;
  onSwitchWorkspace: (workspaceId: string) => void;
  onManageTeams: () => void;
}

const ROLE_LABEL: Record<SwitcherWorkspaceItem['role'], string> = {
  owner: '所有者',
  admin: '管理员',
  member: '成员',
};

/** Compact sidebar switcher for moving cleanly between Personal and Team workspaces. */
export function WorkspaceSwitcher({
  workspaces,
  activeWorkspaceId,
  fallbackName,
  onSwitchWorkspace,
  onManageTeams,
}: WorkspaceSwitcherProps) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) {
        setOpen(false);
      }
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false);
    };
    document.addEventListener('mousedown', onPointerDown);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [open]);

  const current = workspaces.find((ws) => ws.id === activeWorkspaceId) ?? workspaces[0];
  const label = current?.name ?? fallbackName;
  const isTeam = current?.kind === 'team';

  return (
    <div ref={rootRef} className="relative border-b border-[var(--sm-hairline)] px-2 py-2">
      <button
        type="button"
        aria-expanded={open}
        aria-label="切换工作空间"
        onClick={() => setOpen((prev) => !prev)}
        className="sm-pressable flex w-full cursor-pointer items-center justify-between gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-2.5 py-1.5 text-left hover:border-[var(--sm-border-hover)]"
      >
        <span className="flex min-w-0 items-center gap-2">
          <span
            className={cn(
              'flex h-5 w-5 shrink-0 items-center justify-center rounded-[5px] text-[10.5px] font-semibold',
              isTeam
                ? 'bg-[var(--sm-accent-fill)] text-[var(--sm-accent-text)]'
                : 'bg-[var(--sm-bg-pill)] text-[var(--sm-text-muted)]',
            )}
          >
            {label.slice(0, 1).toUpperCase()}
          </span>
          <span className="min-w-0 truncate text-[12px] font-medium text-[var(--sm-text)]">
            {label}
          </span>
        </span>
        <span className="flex shrink-0 items-center gap-1">
          <span className="rounded bg-[var(--sm-bg-pill)] px-1.5 py-0.5 text-[10px] text-[var(--sm-text-muted)]">
            {isTeam ? '团队' : '个人'}
          </span>
          <ChevronIcon
            direction="down"
            size={11}
            className={cn('text-[var(--sm-text-muted)] transition-transform', open && 'rotate-180')}
          />
        </span>
      </button>

      {open ? (
        <div
          role="menu"
          className="absolute left-2 right-2 top-[calc(100%-2px)] z-[70] rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] p-1 shadow-[var(--sm-shadow-dialog)]"
        >
          <div className="px-2 py-1 text-[10px] font-semibold uppercase tracking-[0.06em] text-[var(--sm-text-muted)]">
            切换工作空间（{workspaces.length}）
          </div>
          <div className="max-h-56 space-y-0.5 overflow-y-auto">
            {workspaces.map((ws) => {
              const active = ws.id === activeWorkspaceId;
              return (
                <button
                  key={ws.id}
                  type="button"
                  role="menuitem"
                  onClick={() => {
                    setOpen(false);
                    if (!active) onSwitchWorkspace(ws.id);
                  }}
                  className={cn(
                    'flex w-full cursor-pointer items-center justify-between gap-2 rounded-[6px] px-2 py-1.5 text-left text-[12px]',
                    active
                      ? 'bg-[var(--sm-bg-selected)] font-medium text-[var(--sm-text)]'
                      : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
                  )}
                >
                  <span className="min-w-0 truncate">{ws.name}</span>
                  <span className="shrink-0 text-[10px] opacity-80">
                    {ws.kind === 'personal' ? '个人' : ROLE_LABEL[ws.role]}
                  </span>
                </button>
              );
            })}
          </div>
          <div className="mt-1 border-t border-[var(--sm-hairline)] pt-1">
            <button
              type="button"
              role="menuitem"
              onClick={() => {
                setOpen(false);
                onManageTeams();
              }}
              className="flex w-full cursor-pointer items-center gap-1.5 rounded-[6px] px-2 py-1.5 text-left text-[11.5px] font-medium text-[var(--sm-accent-text)] hover:bg-[var(--sm-bg-hover)]"
            >
              <UsersIcon size={13} />
              <span>管理团队空间与成员</span>
            </button>
          </div>
        </div>
      ) : null}
    </div>
  );
}
