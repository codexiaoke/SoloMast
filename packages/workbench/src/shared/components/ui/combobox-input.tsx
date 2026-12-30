import { type CSSProperties, useEffect, useId, useLayoutEffect, useRef, useState } from 'react';

import { cn } from '../../lib/cn';
import { CheckIcon, ChevronIcon, CloseIcon } from '../icons/glyphs';

export interface ComboboxInputProps {
  id?: string;
  value: string;
  onChange: (next: string) => void;
  suggestions: readonly string[];
  placeholder?: string;
  emptyHint?: string;
  ariaLabel?: string;
  invalid?: boolean;
  maxLength?: number;
  className?: string;
}

/** Editable combobox allowing either selecting an existing value or typing a custom free-form entry. */
export function ComboboxInput({
  id,
  value,
  onChange,
  suggestions,
  placeholder = '选择或直接输入自定义分类',
  emptyHint,
  ariaLabel,
  invalid,
  maxLength = 64,
  className,
}: ComboboxInputProps) {
  const [open, setOpen] = useState(false);
  const [menuStyle, setMenuStyle] = useState<CSSProperties | undefined>(undefined);
  const rootRef = useRef<HTMLDivElement>(null);
  const shellRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const listId = useId();

  const normalizedQuery = value.trim().toLowerCase();
  const filtered = suggestions.filter(
    (item) => !normalizedQuery || item.toLowerCase().includes(normalizedQuery),
  );
  const exactMatch = suggestions.some((item) => item.toLowerCase() === normalizedQuery);
  const canCreateCustom = Boolean(value.trim()) && !exactMatch;

  // Position the floating suggestion panel in viewport coordinates so modal overflow never clips it.
  useLayoutEffect(() => {
    if (!open || !shellRef.current) return;
    const rect = shellRef.current.getBoundingClientRect();
    const spaceBelow = window.innerHeight - rect.bottom - 12;
    const spaceAbove = rect.top - 12;
    const openUp = spaceBelow < 200 && spaceAbove > spaceBelow;
    setMenuStyle({
      position: 'fixed',
      left: Math.max(12, Math.min(rect.left, window.innerWidth - rect.width - 12)),
      width: rect.width,
      ...(openUp ? { bottom: window.innerHeight - rect.top + 6 } : { top: rect.bottom + 6 }),
    });
  }, [open]);

  // Close floating list on outside click, Escape, resize, or external scroll.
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
    const onViewportChange = (event: Event) => {
      if (event.type === 'scroll' && listRef.current?.contains(event.target as Node)) return;
      setOpen(false);
    };
    document.addEventListener('mousedown', onPointerDown);
    document.addEventListener('keydown', onKeyDown);
    window.addEventListener('resize', onViewportChange);
    window.addEventListener('scroll', onViewportChange, true);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown);
      window.removeEventListener('resize', onViewportChange);
      window.removeEventListener('scroll', onViewportChange, true);
    };
  }, [open]);

  const selectValue = (next: string) => {
    onChange(next);
    setOpen(false);
  };

  return (
    <div ref={rootRef} className={cn('relative block w-full', className)}>
      <div
        ref={shellRef}
        className={cn(
          'sm-input-shell flex h-9 w-full items-center gap-1.5 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 transition-colors',
          open && 'border-[var(--sm-focus-ring)]',
        )}
      >
        <input
          ref={inputRef}
          id={id}
          type="text"
          role="combobox"
          aria-label={ariaLabel}
          aria-invalid={invalid}
          aria-expanded={open}
          aria-controls={listId}
          aria-autocomplete="list"
          maxLength={maxLength}
          value={value}
          onFocus={() => setOpen(true)}
          onChange={(event) => {
            onChange(event.target.value);
            if (!open) setOpen(true);
          }}
          onKeyDown={(event) => {
            if (event.nativeEvent.isComposing) return;
            if (event.key === 'Enter' && open) {
              event.preventDefault();
              setOpen(false);
            }
          }}
          placeholder={placeholder}
          className="min-w-0 flex-1 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
        />

        {value ? (
          <button
            type="button"
            aria-label="清空分类"
            onClick={() => {
              onChange('');
              inputRef.current?.focus();
            }}
            className="inline-flex h-5 w-5 shrink-0 cursor-pointer items-center justify-center rounded text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]"
          >
            <CloseIcon size={11} />
          </button>
        ) : null}

        <button
          type="button"
          tabIndex={-1}
          aria-label="展开分类建议"
          onClick={() => {
            setOpen((prev) => !prev);
            inputRef.current?.focus();
          }}
          className="inline-flex h-5 w-5 shrink-0 cursor-pointer items-center justify-center rounded text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]"
        >
          <ChevronIcon
            direction="down"
            size={13}
            className={cn('transition-transform', open && 'rotate-180')}
          />
        </button>
      </div>

      {open && (filtered.length > 0 || canCreateCustom || Boolean(emptyHint)) ? (
        <div
          ref={listRef}
          id={listId}
          role="listbox"
          aria-label={ariaLabel ?? '分类选项'}
          style={menuStyle}
          className="z-[70] max-h-[210px] overflow-y-auto rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] p-1 shadow-[var(--sm-shadow-dialog)]"
        >
          {filtered.length === 0 && !canCreateCustom && emptyHint ? (
            <p className="px-2.5 py-2 text-[12px] text-[var(--sm-text-muted)]">{emptyHint}</p>
          ) : null}
          {filtered.map((item) => {
            const selected = item.toLowerCase() === normalizedQuery;
            return (
              <button
                key={item}
                type="button"
                role="option"
                aria-selected={selected}
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => selectValue(item)}
                className={cn(
                  'flex w-full cursor-pointer items-center justify-between gap-2 rounded-[6px] px-2.5 py-1.5 text-left text-[12.5px] transition-colors',
                  selected
                    ? 'bg-[var(--sm-bg-selected)] font-medium text-[var(--sm-text)]'
                    : 'text-[var(--sm-text)] hover:bg-[var(--sm-bg-hover)]',
                )}
              >
                <span className="truncate">{item}</span>
                {selected ? (
                  <CheckIcon size={13} className="shrink-0 text-[var(--sm-tint-indigo-fg)]" />
                ) : null}
              </button>
            );
          })}

          {canCreateCustom ? (
            <button
              type="button"
              role="option"
              aria-selected={false}
              onMouseDown={(event) => event.preventDefault()}
              onClick={() => selectValue(value.trim())}
              className="flex w-full cursor-pointer items-center justify-between gap-2 rounded-[6px] px-2.5 py-1.5 text-left text-[12.5px] text-[var(--sm-tint-indigo-fg)] transition-colors hover:bg-[var(--sm-bg-hover)]"
            >
              <span className="truncate">使用新分类「{value.trim()}」</span>
            </button>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
