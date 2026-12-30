import { type CSSProperties, useEffect, useLayoutEffect, useRef, useState } from 'react';

import { cn } from '../../lib/cn';
import { CalendarIcon, ChevronIcon } from '../icons/glyphs';

const WEEKDAYS = ['一', '二', '三', '四', '五', '六', '日'] as const;

function formatLocalIsoDate(date: Date): string {
  return `${String(date.getFullYear()).padStart(4, '0')}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`;
}

/** Returns today's local ISO calendar date string (YYYY-MM-DD). */
export function getTodayIsoDate(): string {
  return formatLocalIsoDate(new Date());
}

/** Returns tomorrow's local ISO calendar date string (YYYY-MM-DD). */
export function getTomorrowIsoDate(): string {
  const next = new Date();
  next.setDate(next.getDate() + 1);
  return formatLocalIsoDate(next);
}

function parseIsoDate(iso: string): { year: number; month: number; day: number } {
  const fallback = new Date();
  if (!iso) {
    return {
      year: fallback.getFullYear(),
      month: fallback.getMonth() + 1,
      day: fallback.getDate(),
    };
  }
  const parts = iso.split('-').map((n) => Number.parseInt(n, 10));
  const year = parts[0] && !Number.isNaN(parts[0]) ? parts[0] : fallback.getFullYear();
  const month = parts[1] && !Number.isNaN(parts[1]) ? parts[1] : fallback.getMonth() + 1;
  const day = parts[2] && !Number.isNaN(parts[2]) ? parts[2] : fallback.getDate();
  return { year, month, day };
}

function formatIsoDate(year: number, month: number, day: number): string {
  return `${String(year).padStart(4, '0')}-${String(month).padStart(2, '0')}-${String(day).padStart(2, '0')}`;
}

export interface DatePickerProps {
  /** ISO calendar date string (YYYY-MM-DD), or empty string when unset. */
  value: string;
  onChange: (nextIso: string) => void;
  onClear?: () => void;
  placeholder?: string;
  ariaLabel?: string;
  align?: 'left' | 'right';
  className?: string;
}

/** Custom viewport-positioned calendar popover supporting empty dates and quick Today/Tomorrow selection. */
export function DatePicker({
  value,
  onChange,
  onClear,
  placeholder = '设日期',
  ariaLabel = '选择日期',
  align = 'right',
  className,
}: DatePickerProps) {
  const parsed = parseIsoDate(value);
  const [open, setOpen] = useState(false);
  const [viewYear, setViewYear] = useState(parsed.year);
  const [viewMonth, setViewMonth] = useState(parsed.month);
  const [menuStyle, setMenuStyle] = useState<CSSProperties | undefined>(undefined);
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const next = parseIsoDate(value);
    setViewYear(next.year);
    setViewMonth(next.month);
  }, [value]);

  // Anchor calendar popup in viewport coordinates so scroll containers never clip it.
  useLayoutEffect(() => {
    if (!open || !triggerRef.current) return;
    const rect = triggerRef.current.getBoundingClientRect();
    const width = 236;
    const spaceBelow = window.innerHeight - rect.bottom - 12;
    const spaceAbove = rect.top - 12;
    const openUp = spaceBelow < 280 && spaceAbove > spaceBelow;
    const left =
      align === 'right'
        ? Math.max(12, Math.min(rect.right - width, window.innerWidth - width - 12))
        : Math.max(12, Math.min(rect.left, window.innerWidth - width - 12));
    setMenuStyle({
      position: 'fixed',
      left,
      width,
      ...(openUp ? { bottom: window.innerHeight - rect.top + 6 } : { top: rect.bottom + 6 }),
    });
  }, [align, open]);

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
      if (event.type === 'scroll' && panelRef.current?.contains(event.target as Node)) return;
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

  const firstWeekday = (new Date(viewYear, viewMonth - 1, 1).getDay() + 6) % 7;
  const daysInMonth = new Date(viewYear, viewMonth, 0).getDate();
  const cells: Array<{ key: string; day: number | null }> = [];
  for (let i = 0; i < firstWeekday; i += 1) {
    cells.push({ key: `pad-${viewYear}-${viewMonth}-${i}`, day: null });
  }
  for (let d = 1; d <= daysInMonth; d += 1) {
    cells.push({ key: formatIsoDate(viewYear, viewMonth, d), day: d });
  }

  const stepMonth = (delta: number) => {
    let nextMonth = viewMonth + delta;
    let nextYear = viewYear;
    if (nextMonth < 1) {
      nextMonth = 12;
      nextYear -= 1;
    } else if (nextMonth > 12) {
      nextMonth = 1;
      nextYear += 1;
    }
    setViewYear(nextYear);
    setViewMonth(nextMonth);
  };

  const todayIso = getTodayIsoDate();
  const tomorrowIso = getTomorrowIsoDate();
  const displayLabel = !value
    ? placeholder
    : value === todayIso
      ? '今天'
      : value === tomorrowIso
        ? '明天'
        : value.slice(5);

  return (
    <div ref={rootRef} className={cn('relative inline-block', className)}>
      <button
        ref={triggerRef}
        type="button"
        aria-label={value ? `${ariaLabel}（当前 ${value}）` : ariaLabel}
        aria-expanded={open}
        onClick={() => setOpen((prev) => !prev)}
        className={cn(
          'sm-mono sm-pressable inline-flex min-h-[26px] cursor-pointer items-center gap-1 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2 text-[11px] hover:border-[var(--sm-border-hover)] hover:text-[var(--sm-text)]',
          value && value < todayIso
            ? 'border-[var(--sm-tint-amber-border)] text-[var(--sm-tint-amber-fg)]'
            : 'text-[var(--sm-text-muted)]',
        )}
      >
        <CalendarIcon size={12} />
        <span>{displayLabel}</span>
      </button>

      {open ? (
        <div
          ref={panelRef}
          role="dialog"
          aria-label={ariaLabel}
          style={menuStyle}
          className="z-[70] rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] p-2.5 shadow-[var(--sm-shadow-dialog)]"
        >
          <div className="mb-2 flex items-center justify-between">
            <button
              type="button"
              aria-label="上个月"
              onClick={() => stepMonth(-1)}
              className="inline-flex h-6 w-6 cursor-pointer items-center justify-center rounded-[5px] text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]"
            >
              <ChevronIcon direction="left" size={13} />
            </button>
            <span className="sm-mono text-[12px] font-semibold text-[var(--sm-text)]">
              {viewYear} 年 {viewMonth} 月
            </span>
            <button
              type="button"
              aria-label="下个月"
              onClick={() => stepMonth(1)}
              className="inline-flex h-6 w-6 cursor-pointer items-center justify-center rounded-[5px] text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]"
            >
              <ChevronIcon direction="right" size={13} />
            </button>
          </div>

          <div className="mb-1 grid grid-cols-7 gap-0.5 text-center text-[10.5px] text-[var(--sm-text-muted)]">
            {WEEKDAYS.map((day) => (
              <span key={day} className="py-0.5">
                {day}
              </span>
            ))}
          </div>

          <div className="grid grid-cols-7 gap-0.5">
            {cells.map((cell) => {
              if (cell.day === null) return <span key={cell.key} />;
              const iso = formatIsoDate(viewYear, viewMonth, cell.day);
              const selected = iso === value;
              const isToday = iso === todayIso;
              return (
                <button
                  key={cell.key}
                  type="button"
                  onClick={() => {
                    onChange(iso);
                    setOpen(false);
                  }}
                  className={cn(
                    'sm-mono flex h-7 w-7 cursor-pointer items-center justify-center rounded-[6px] text-[11.5px] transition-colors',
                    selected
                      ? 'bg-[var(--sm-cta-bg)] font-semibold text-[var(--sm-cta-fg)]'
                      : isToday
                        ? 'border border-[var(--sm-tint-indigo-border)] text-[var(--sm-tint-indigo-fg)] hover:bg-[var(--sm-bg-hover)]'
                        : 'text-[var(--sm-text)] hover:bg-[var(--sm-bg-hover)]',
                  )}
                >
                  {cell.day}
                </button>
              );
            })}
          </div>

          <div className="mt-2 flex items-center justify-between gap-1 border-t border-[var(--sm-hairline)] pt-2">
            <div className="flex items-center gap-1">
              <button
                type="button"
                onClick={() => {
                  onChange(todayIso);
                  setOpen(false);
                }}
                className="cursor-pointer rounded-[5px] px-2 py-0.5 text-[11px] text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]"
              >
                今天
              </button>
              <button
                type="button"
                onClick={() => {
                  onChange(tomorrowIso);
                  setOpen(false);
                }}
                className="cursor-pointer rounded-[5px] px-2 py-0.5 text-[11px] text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]"
              >
                明天
              </button>
            </div>
            {value && onClear ? (
              <button
                type="button"
                onClick={() => {
                  onClear();
                  setOpen(false);
                }}
                className="cursor-pointer rounded-[5px] px-2 py-0.5 text-[11px] text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]"
              >
                清除
              </button>
            ) : null}
          </div>
        </div>
      ) : null}
    </div>
  );
}
