import { useEffect, useRef, useState } from 'react';

import { cn } from '../../lib/cn';
import { CalendarIcon, ChevronIcon } from '../icons/glyphs';

const WEEKDAYS = ['一', '二', '三', '四', '五', '六', '日'] as const;

function parseIsoDate(iso: string): { year: number; month: number; day: number } {
  const parts = iso.split('-').map((n) => Number.parseInt(n, 10));
  const year = parts[0] && !Number.isNaN(parts[0]) ? parts[0] : 2026;
  const month = parts[1] && !Number.isNaN(parts[1]) ? parts[1] : 12;
  const day = parts[2] && !Number.isNaN(parts[2]) ? parts[2] : 29;
  return { year, month, day };
}

function formatIsoDate(year: number, month: number, day: number): string {
  return `${String(year).padStart(4, '0')}-${String(month).padStart(2, '0')}-${String(day).padStart(2, '0')}`;
}

export interface DatePickerProps {
  /** ISO calendar date string (YYYY-MM-DD). */
  value: string;
  onChange: (nextIso: string) => void;
  ariaLabel?: string;
  align?: 'left' | 'right';
  className?: string;
}

/** Custom anchored calendar popover replacing browser-native date input controls. */
export function DatePicker({
  value,
  onChange,
  ariaLabel = '选择截止日期',
  align = 'right',
  className,
}: DatePickerProps) {
  const parsed = parseIsoDate(value);
  const [open, setOpen] = useState(false);
  const [viewYear, setViewYear] = useState(parsed.year);
  const [viewMonth, setViewMonth] = useState(parsed.month);
  const rootRef = useRef<HTMLDivElement>(null);

  // Sync displayed calendar month when parent updates the controlled ISO date.
  useEffect(() => {
    const next = parseIsoDate(value);
    setViewYear(next.year);
    setViewMonth(next.month);
  }, [value]);

  // Dismiss calendar popover on outside pointer interaction or Escape key.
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

  const shortLabel = value.slice(5);

  return (
    <div ref={rootRef} className={cn('relative inline-block', className)}>
      <button
        type="button"
        aria-label={`${ariaLabel}（当前 ${value}）`}
        aria-expanded={open}
        onClick={() => setOpen((prev) => !prev)}
        className="sm-mono sm-pressable inline-flex min-h-[24px] cursor-pointer items-center gap-1 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2 text-[11px] text-[var(--sm-text-muted)] hover:border-[var(--sm-border-hover)] hover:text-[var(--sm-text)]"
      >
        <CalendarIcon size={12} />
        <span>{shortLabel}</span>
      </button>

      {open ? (
        <div
          role="dialog"
          aria-label={ariaLabel}
          className={cn(
            'absolute top-[calc(100%+6px)] z-50 w-[236px] rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] p-2.5 shadow-[var(--sm-shadow-dialog)]',
            align === 'right' ? 'right-0' : 'left-0',
          )}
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
              if (cell.day === null) {
                return <span key={cell.key} />;
              }
              const iso = formatIsoDate(viewYear, viewMonth, cell.day);
              const selected = iso === value;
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
                      : 'text-[var(--sm-text)] hover:bg-[var(--sm-bg-hover)]',
                  )}
                >
                  {cell.day}
                </button>
              );
            })}
          </div>

          <div className="mt-2 flex items-center justify-between border-t border-[var(--sm-hairline)] pt-2">
            <button
              type="button"
              onClick={() => {
                onChange('2026-12-29');
                setOpen(false);
              }}
              className="cursor-pointer rounded-[5px] px-2 py-0.5 text-[11px] text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]"
            >
              今天
            </button>
            <button
              type="button"
              onClick={() => {
                onChange('2026-12-30');
                setOpen(false);
              }}
              className="cursor-pointer rounded-[5px] px-2 py-0.5 text-[11px] text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]"
            >
              明天
            </button>
          </div>
        </div>
      ) : null}
    </div>
  );
}
