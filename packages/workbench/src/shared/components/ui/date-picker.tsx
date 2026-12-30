import { type CSSProperties, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';

import { cn } from '../../lib/cn';
import { CalendarIcon, ChevronIcon, CloseIcon } from '../icons/glyphs';
import {
  DatePickerCalendar,
  getTodayIsoDate,
  getTomorrowIsoDate,
  parseIsoDate,
} from './date-picker-calendar';

export { getTodayIsoDate, getTomorrowIsoDate } from './date-picker-calendar';

const PANEL_WIDTH = 256;

export interface DatePickerProps {
  /** ISO calendar date string (YYYY-MM-DD), or empty string when unset. */
  value: string;
  onChange: (nextIso: string) => void;
  onClear?: () => void;
  placeholder?: string;
  ariaLabel?: string;
  align?: 'left' | 'right';
  /** Render as a standard 36px full-width form input matching text inputs and PopoverSelect. */
  fullWidth?: boolean;
  /** Highlight past dates in amber warning tone (defaults to true in compact mode, false in form field mode). */
  highlightOverdue?: boolean;
  className?: string;
}

/**
 * Custom viewport-positioned calendar popover supporting both compact toolbar/row pills
 * and full-width form inputs, with quick shortcuts and dialog-safe Escape handling.
 */
export function DatePicker({
  value,
  onChange,
  onClear,
  placeholder = '设日期',
  ariaLabel = '选择日期',
  align = 'left',
  fullWidth = false,
  highlightOverdue,
  className,
}: DatePickerProps) {
  const parsed = parseIsoDate(value);
  const [open, setOpen] = useState(false);
  const [viewYear, setViewYear] = useState(parsed.year);
  const [viewMonth, setViewMonth] = useState(parsed.month);
  // Keep the first measurement out of flow so a centered dialog cannot move its own trigger.
  const [menuStyle, setMenuStyle] = useState<CSSProperties>({ position: 'fixed' });
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);

  const isField = fullWidth || Boolean(className?.includes('w-full'));
  const showOverdue = highlightOverdue ?? !isField;

  useEffect(() => {
    const next = parseIsoDate(value);
    setViewYear(next.year);
    setViewMonth(next.month);
  }, [value]);

  // Measure the rendered calendar panel and anchor it cleanly in viewport coordinates.
  useLayoutEffect(() => {
    if (!open || !triggerRef.current) return;
    const rect = triggerRef.current.getBoundingClientRect();
    const panelHeight = panelRef.current?.offsetHeight || 268;
    const spaceBelow = window.innerHeight - rect.bottom - 12;
    const spaceAbove = rect.top - 12;
    const openUp = spaceBelow < panelHeight && spaceAbove > spaceBelow;

    const rawLeft = align === 'right' ? rect.right - PANEL_WIDTH : rect.left;
    const left = Math.max(12, Math.min(rawLeft, window.innerWidth - PANEL_WIDTH - 12));
    const rawTop = openUp ? rect.top - panelHeight - 6 : rect.bottom + 6;
    const top = Math.max(12, Math.min(rawTop, window.innerHeight - panelHeight - 12));

    setMenuStyle({ position: 'fixed', left, top, width: PANEL_WIDTH });
  }, [align, open]);

  // Close calendar on outside click, Escape (captured before parent <dialog> closes), or resize/scroll.
  useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: MouseEvent) => {
      const target = event.target as Node;
      if (!rootRef.current?.contains(target) && !panelRef.current?.contains(target)) {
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
      if (event.type === 'scroll' && panelRef.current?.contains(event.target as Node)) return;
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

  const stepMonth = (delta: number) => {
    let nextMonth = viewMonth + delta;
    let nextYear = viewYear;
    while (nextMonth < 1) {
      nextMonth += 12;
      nextYear -= 1;
    }
    while (nextMonth > 12) {
      nextMonth -= 12;
      nextYear += 1;
    }
    setViewYear(nextYear);
    setViewMonth(nextMonth);
  };

  const todayIso = getTodayIsoDate();
  const tomorrowIso = getTomorrowIsoDate();
  const currentYear = todayIso.slice(0, 4);
  function displayLabel() {
    if (!value) return placeholder;
    if (isField) return value;
    if (value === todayIso) return '今天';
    if (value === tomorrowIso) return '明天';
    const thisYear = value.startsWith(currentYear);
    return thisYear ? value.slice(5) : value;
  }
  const isOverdue = showOverdue && Boolean(value) && value < todayIso;

  // Portal into the nearest open <dialog> (to stay in its top layer) or document.body.
  const portalTarget =
    typeof document !== 'undefined'
      ? (rootRef.current?.closest('dialog[open]') ?? document.body)
      : null;

  return (
    <div
      ref={rootRef}
      className={cn('relative', isField ? 'block w-full' : 'inline-block', className)}
    >
      {isField ? (
        <div className="relative flex w-full items-center">
          <button
            ref={triggerRef}
            type="button"
            aria-label={value ? `${ariaLabel}（当前 ${value}）` : ariaLabel}
            aria-expanded={open}
            onClick={() => setOpen((prev) => !prev)}
            className={cn(
              'sm-field-trigger sm-pressable flex h-9 w-full cursor-pointer items-center justify-between gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] transition-colors hover:border-[var(--sm-border-hover)]',
              value && onClear && 'pr-8',
            )}
          >
            <span className="flex min-w-0 items-center gap-2">
              <CalendarIcon size={14} className="shrink-0 text-[var(--sm-text-muted)]" />
              <span
                className={cn(
                  'truncate',
                  value ? 'sm-mono text-[var(--sm-text)]' : 'text-[var(--sm-text-muted)]',
                )}
              >
                {displayLabel()}
              </span>
            </span>
            {!value || !onClear ? (
              <ChevronIcon
                direction="down"
                size={13}
                className={cn(
                  'shrink-0 text-[var(--sm-text-muted)] transition-transform',
                  open && 'rotate-180',
                )}
              />
            ) : null}
          </button>
          {value && onClear ? (
            <button
              type="button"
              aria-label="清除日期"
              onClick={onClear}
              className="absolute right-2 inline-flex h-5 w-5 cursor-pointer items-center justify-center rounded-[4px] text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]"
            >
              <CloseIcon size={11} />
            </button>
          ) : null}
        </div>
      ) : (
        <button
          ref={triggerRef}
          type="button"
          aria-label={value ? `${ariaLabel}（当前 ${value}）` : ariaLabel}
          aria-expanded={open}
          onClick={() => setOpen((prev) => !prev)}
          className={cn(
            'sm-pressable inline-flex cursor-pointer items-center rounded-[var(--sm-radius-md)] px-2 hover:text-[var(--sm-text)]',
            'sm-field-trigger sm-mono min-h-[26px] gap-1 border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] text-[11px] hover:border-[var(--sm-border-hover)]',
            isOverdue
              ? 'border-[var(--sm-tint-amber-border)] text-[var(--sm-tint-amber-fg)]'
              : 'text-[var(--sm-text-muted)]',
          )}
        >
          <CalendarIcon size={12} className="shrink-0" />
          <span>{displayLabel()}</span>
        </button>
      )}

      {open && portalTarget
        ? createPortal(
            <DatePickerCalendar
              panelRef={panelRef}
              ariaLabel={ariaLabel}
              style={menuStyle}
              value={value}
              viewYear={viewYear}
              viewMonth={viewMonth}
              todayIso={todayIso}
              tomorrowIso={tomorrowIso}
              onStepYear={(delta) => setViewYear((y) => y + delta)}
              onStepMonth={stepMonth}
              onSelect={(iso) => {
                onChange(iso);
                setOpen(false);
              }}
              onClear={
                onClear
                  ? () => {
                      onClear();
                      setOpen(false);
                    }
                  : undefined
              }
            />,
            portalTarget,
          )
        : null}
    </div>
  );
}
