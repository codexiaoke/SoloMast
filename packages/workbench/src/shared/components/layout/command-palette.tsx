import { useEffect, useMemo, useRef, useState } from 'react';

import { cn } from '../../lib/cn';
import { SearchIcon } from '../icons/glyphs';
import { KbdKey } from '../ui/badge';

export interface CommandItem {
  id: string;
  group: string;
  title: string;
  subtitle?: string;
  shortcut?: string;
  keywords?: string;
  onSelect: () => void;
}

export interface CommandPaletteProps {
  open: boolean;
  onClose: () => void;
  items: readonly CommandItem[];
}

/** Keyboard-first global command palette triggered via Cmd/Ctrl+K with live search filtering. */
export function CommandPalette({ open, onClose, items }: CommandPaletteProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState('');
  const [activeIndex, setActiveIndex] = useState(0);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return items;
    return items.filter((item) => {
      const haystack =
        `${item.title} ${item.subtitle ?? ''} ${item.group} ${item.keywords ?? ''}`.toLowerCase();
      return haystack.includes(q);
    });
  }, [items, query]);

  // Manage native <dialog> showModal/close and focus search input upon opening.
  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (open && !dialog.open) {
      setQuery('');
      setActiveIndex(0);
      dialog.showModal();
      requestAnimationFrame(() => inputRef.current?.focus());
    } else if (!open && dialog.open) {
      dialog.close();
    }
  }, [open]);

  // Clamp active highlight index whenever filtered result length shrinks.
  useEffect(() => {
    if (activeIndex >= filtered.length) {
      setActiveIndex(0);
    }
  }, [activeIndex, filtered.length]);

  const executeItem = (item: CommandItem | undefined) => {
    if (!item) return;
    onClose();
    item.onSelect();
  };

  return (
    <dialog
      ref={dialogRef}
      aria-label="全局命令面板"
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
      onClick={(event) => {
        if (event.target === dialogRef.current) onClose();
      }}
      onKeyDown={(event) => {
        if (event.key === 'Escape') {
          event.preventDefault();
          onClose();
        } else if (event.key === 'ArrowDown') {
          event.preventDefault();
          setActiveIndex((prev) => (filtered.length === 0 ? 0 : (prev + 1) % filtered.length));
        } else if (event.key === 'ArrowUp') {
          event.preventDefault();
          setActiveIndex((prev) =>
            filtered.length === 0 ? 0 : (prev - 1 + filtered.length) % filtered.length,
          );
        } else if (event.key === 'Enter') {
          event.preventDefault();
          executeItem(filtered[activeIndex]);
        }
      }}
      className="sm-dialog-modal"
    >
      <div className="flex max-h-[min(520px,80dvh)] flex-col">
        <div className="flex items-center gap-2.5 border-b border-[var(--sm-hairline)] px-4 py-3">
          <SearchIcon size={15} className="shrink-0 text-[var(--sm-text-muted)]" />
          <input
            ref={inputRef}
            type="text"
            value={query}
            onChange={(event) => {
              setQuery(event.target.value);
              setActiveIndex(0);
            }}
            placeholder="跳转项目、想法、审批单、时间线或切换主题…"
            aria-label="搜索命令与对象"
            className="sm-bare-input min-h-[26px] w-full border-0 bg-transparent text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
          />
          <KbdKey>ESC</KbdKey>
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto p-1.5">
          {filtered.length === 0 ? (
            <div className="px-4 py-8 text-center text-[12.5px] text-[var(--sm-text-muted)]">
              未找到匹配「{query}」的页面或对象
            </div>
          ) : (
            <div role="listbox" aria-label="命令结果" className="space-y-0.5">
              {filtered.map((item, index) => {
                const active = index === activeIndex;
                return (
                  <button
                    key={item.id}
                    type="button"
                    role="option"
                    aria-selected={active}
                    onMouseEnter={() => setActiveIndex(index)}
                    onClick={() => executeItem(item)}
                    className={cn(
                      'flex w-full cursor-pointer items-center justify-between gap-3 rounded-[var(--sm-radius-md)] px-3 py-2 text-left transition-colors',
                      active
                        ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)]'
                        : 'text-[var(--sm-text)] hover:bg-[var(--sm-bg-hover)]',
                    )}
                  >
                    <div className="min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="rounded bg-[var(--sm-bg-pill)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--sm-text-muted)]">
                          {item.group}
                        </span>
                        <span className="truncate text-[12.5px] font-medium">{item.title}</span>
                      </div>
                      {item.subtitle ? (
                        <p className="mt-0.5 truncate text-[11px] text-[var(--sm-text-muted)]">
                          {item.subtitle}
                        </p>
                      ) : null}
                    </div>
                    {item.shortcut ? <KbdKey>{item.shortcut}</KbdKey> : null}
                  </button>
                );
              })}
            </div>
          )}
        </div>

        <div className="flex items-center justify-between border-t border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3.5 py-2 text-[11px] text-[var(--sm-text-muted)]">
          <div className="flex items-center gap-3">
            <span className="inline-flex items-center gap-1">
              <KbdKey>↑</KbdKey>
              <KbdKey>↓</KbdKey> 选择
            </span>
            <span className="inline-flex items-center gap-1">
              <KbdKey>↵</KbdKey> 打开
            </span>
          </div>
          <span className="sm-mono">{filtered.length} 项可用</span>
        </div>
      </div>
    </dialog>
  );
}
