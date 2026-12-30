import { type CSSProperties, useEffect, useId, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';

import { cn } from '../../lib/cn';
import { CheckIcon, ChevronIcon } from '../icons/glyphs';
import { type SemanticTone, StatusDot } from './badge';

export interface PopoverSelectOption<T extends string> {
  id: T;
  label: string;
  description?: string;
  tone?: SemanticTone;
}

export interface PopoverSelectProps<T extends string> {
  value: T;
  options: readonly PopoverSelectOption<T>[];
  onChange: (next: T) => void;
  ariaLabel: string;
  prefixLabel?: string;
  align?: 'left' | 'right';
  compact?: boolean;
  fullWidth?: boolean;
  className?: string;
}

/** Custom accessible popover selector supporting compact toolbar pills and full-width form fields. */
export function PopoverSelect<T extends string>({
  value,
  options,
  onChange,
  ariaLabel,
  prefixLabel,
  align = 'left',
  compact = false,
  fullWidth = false,
  className,
}: PopoverSelectProps<T>) {
  const [open, setOpen] = useState(false);
  // Keep the first measurement out of flow so a centered dialog cannot move its own trigger.
  const [menuStyle, setMenuStyle] = useState<CSSProperties>({ position: 'fixed' });
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const listId = useId();
  const activeOption = options.find((item) => item.id === value) ?? options[0];
  const isField = fullWidth || Boolean(className?.includes('w-full'));

  // Position the listbox in viewport coordinates so scrollable modals never clip the popover.
  useLayoutEffect(() => {
    if (!open || !triggerRef.current) return;
    const rect = triggerRef.current.getBoundingClientRect();
    const menuWidth = isField ? Math.max(rect.width, 200) : Math.max(rect.width, 210);
    const spaceBelow = window.innerHeight - rect.bottom - 12;
    const spaceAbove = rect.top - 12;
    const openUp = spaceBelow < 220 && spaceAbove > spaceBelow;
    const left =
      align === 'right'
        ? Math.max(12, rect.right - menuWidth)
        : Math.max(12, Math.min(rect.left, window.innerWidth - menuWidth - 12));

    setMenuStyle({
      position: 'fixed',
      left,
      width: isField ? rect.width : undefined,
      minWidth: menuWidth,
      maxWidth: window.innerWidth - 24,
      ...(openUp ? { bottom: window.innerHeight - rect.top + 6 } : { top: rect.bottom + 6 }),
    });
  }, [align, isField, open]);

  // Close floating menu on outside pointer interaction, Escape, resize, or external scroll.
  useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: MouseEvent) => {
      const target = event.target as Node;
      if (!rootRef.current?.contains(target) && !listRef.current?.contains(target)) {
        setOpen(false);
      }
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        setOpen(false);
      }
    };
    const onViewportChange = (event: Event) => {
      if (event.type === 'scroll' && listRef.current?.contains(event.target as Node)) return;
      setOpen(false);
    };
    document.addEventListener('mousedown', onPointerDown);
    document.addEventListener('keydown', onKeyDown, true);
    window.addEventListener('resize', onViewportChange);
    window.addEventListener('scroll', onViewportChange, true);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown, true);
      window.removeEventListener('resize', onViewportChange);
      window.removeEventListener('scroll', onViewportChange, true);
    };
  }, [open]);

  // Portal into the nearest open <dialog> (to stay inside its top layer) or document.body
  // so ancestor transforms or overflow clipping never shift fixed viewport coordinates.
  const portalTarget =
    typeof document !== 'undefined'
      ? (rootRef.current?.closest('dialog[open]') ?? document.body)
      : null;

  return (
    <div
      ref={rootRef}
      className={cn('relative', isField ? 'block w-full' : 'inline-block', className)}
    >
      <button
        ref={triggerRef}
        type="button"
        aria-label={ariaLabel}
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={listId}
        onClick={() => setOpen((prev) => !prev)}
        className={cn(
          'sm-pressable cursor-pointer items-center rounded-[var(--sm-radius-md)] transition-colors',
          'sm-field-trigger border border-[var(--sm-hairline-strong)] text-[var(--sm-text)] hover:border-[var(--sm-border-hover)]',
          isField
            ? 'flex h-9 w-full justify-between gap-2 bg-[var(--sm-bg-well)] px-3 text-[13px]'
            : cn(
                'inline-flex gap-1.5 bg-[var(--sm-bg-pill)] shadow-[var(--sm-rim-top)]',
                compact ? 'min-h-[26px] px-2 text-[11.5px]' : 'min-h-[30px] px-2.5 text-[12px]',
              ),
        )}
      >
        <span className="flex min-w-0 items-center gap-1.5">
          {activeOption?.tone ? <StatusDot tone={activeOption.tone} /> : null}
          {prefixLabel ? (
            <span className="shrink-0 text-[var(--sm-text-muted)]">{prefixLabel}</span>
          ) : null}
          <span className={cn('truncate', isField ? 'font-normal' : 'font-medium')}>
            {activeOption?.label ?? value}
          </span>
        </span>
        <ChevronIcon
          direction="down"
          size={13}
          className={cn(
            'shrink-0 text-[var(--sm-text-muted)] transition-transform',
            open && 'rotate-180',
          )}
        />
      </button>

      {open && portalTarget
        ? createPortal(
            <div
              ref={listRef}
              id={listId}
              role="listbox"
              aria-label={ariaLabel}
              style={menuStyle}
              className="z-[70] max-h-[240px] overflow-y-auto rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] p-1 shadow-[var(--sm-shadow-dialog)]"
            >
              {options.map((option) => {
                const selected = option.id === value;
                return (
                  <button
                    key={option.id}
                    type="button"
                    role="option"
                    aria-selected={selected}
                    onClick={() => {
                      onChange(option.id);
                      setOpen(false);
                    }}
                    className={cn(
                      'flex w-full cursor-pointer items-start justify-between gap-2 rounded-[6px] px-2.5 py-2 text-left transition-colors',
                      selected
                        ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)]'
                        : 'text-[var(--sm-text)] hover:bg-[var(--sm-bg-hover)]',
                    )}
                  >
                    <div className="min-w-0">
                      <div className="flex items-center gap-1.5 text-[12.5px] font-medium">
                        {option.tone ? <StatusDot tone={option.tone} /> : null}
                        <span>{option.label}</span>
                      </div>
                      {option.description ? (
                        <p className="mt-0.5 text-[11px] leading-[1.4] text-[var(--sm-text-muted)]">
                          {option.description}
                        </p>
                      ) : null}
                    </div>
                    {selected ? (
                      <CheckIcon
                        size={13}
                        className="mt-0.5 shrink-0 text-[var(--sm-tint-indigo-fg)]"
                      />
                    ) : null}
                  </button>
                );
              })}
            </div>,
            portalTarget,
          )
        : null}
    </div>
  );
}
