import { useEffect, useId, useRef, useState } from 'react';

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
  className?: string;
}

/** Custom accessible popover selector replacing browser-native select controls. */
export function PopoverSelect<T extends string>({
  value,
  options,
  onChange,
  ariaLabel,
  prefixLabel,
  align = 'left',
  compact = false,
  className,
}: PopoverSelectProps<T>) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const listId = useId();
  const activeOption = options.find((item) => item.id === value) ?? options[0];

  // Close floating menu on outside pointer interaction or Escape key.
  useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) {
        setOpen(false);
      }
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setOpen(false);
      }
    };
    document.addEventListener('mousedown', onPointerDown);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [open]);

  return (
    <div ref={rootRef} className={cn('relative inline-block', className)}>
      <button
        type="button"
        aria-label={ariaLabel}
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={listId}
        onClick={() => setOpen((prev) => !prev)}
        className={cn(
          'sm-pressable inline-flex cursor-pointer items-center gap-1.5 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)] text-[var(--sm-text)] shadow-[var(--sm-rim-top)] hover:border-[var(--sm-border-hover)]',
          compact ? 'min-h-[26px] px-2 text-[11.5px]' : 'min-h-[30px] px-2.5 text-[12px]',
        )}
      >
        {activeOption?.tone ? <StatusDot tone={activeOption.tone} /> : null}
        {prefixLabel ? <span className="text-[var(--sm-text-muted)]">{prefixLabel}</span> : null}
        <span className="font-medium">{activeOption?.label ?? value}</span>
        <ChevronIcon
          direction="down"
          size={12}
          className={cn('text-[var(--sm-text-muted)] transition-transform', open && 'rotate-180')}
        />
      </button>

      {open ? (
        <div
          id={listId}
          role="listbox"
          aria-label={ariaLabel}
          className={cn(
            'absolute top-[calc(100%+6px)] z-50 min-w-[210px] rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] p-1 shadow-[var(--sm-shadow-dialog)]',
            align === 'right' ? 'right-0' : 'left-0',
          )}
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
                  'flex w-full cursor-pointer items-start justify-between gap-2 rounded-[6px] px-2.5 py-1.5 text-left transition-colors',
                  selected
                    ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)]'
                    : 'text-[var(--sm-text)] hover:bg-[var(--sm-bg-hover)]',
                )}
              >
                <div className="min-w-0">
                  <div className="flex items-center gap-1.5 text-[12px] font-medium">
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
        </div>
      ) : null}
    </div>
  );
}
