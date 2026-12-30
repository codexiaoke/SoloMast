import type { CSSProperties, RefObject } from 'react';

import { cn } from '../../lib/cn';
import { ChevronIcon } from '../icons/glyphs';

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
  return getOffsetIsoDate(1);
}

/** Returns a local ISO calendar date string offset by the given number of days from today. */
export function getOffsetIsoDate(days: number): string {
  const next = new Date();
  next.setDate(next.getDate() + days);
  return formatLocalIsoDate(next);
}

/** Parses an ISO calendar date string into numeric year/month/day, falling back to today. */
export function parseIsoDate(iso: string): { year: number; month: number; day: number } {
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

export interface DatePickerCalendarProps {
  panelRef: RefObject<HTMLDivElement | null>;
  ariaLabel: string;
  style: CSSProperties | undefined;
  value: string;
  viewYear: number;
  viewMonth: number;
  todayIso: string;
  tomorrowIso: string;
  onStepYear: (delta: number) => void;
  onStepMonth: (delta: number) => void;
  onSelect: (iso: string) => void;
  onClear?: () => void;
}

/** Floating calendar grid rendered inside DatePicker's top-layer portal. */
export function DatePickerCalendar({
  panelRef,
  ariaLabel,
  style,
  value,
  viewYear,
  viewMonth,
  todayIso,
  tomorrowIso,
  onStepYear,
  onStepMonth,
  onSelect,
  onClear,
}: DatePickerCalendarProps) {
  const firstWeekday = (new Date(viewYear, viewMonth - 1, 1).getDay() + 6) % 7;
  const daysInMonth = new Date(viewYear, viewMonth, 0).getDate();
  const cells: Array<{ key: string; day: number | null }> = [];
  for (let i = 0; i < firstWeekday; i += 1) {
    cells.push({ key: `pad-${viewYear}-${viewMonth}-${i}`, day: null });
  }
  for (let d = 1; d <= daysInMonth; d += 1) {
    cells.push({ key: formatIsoDate(viewYear, viewMonth, d), day: d });
  }

  const nextWeekIso = getOffsetIsoDate(7);
  const navButtonClass =
    'inline-flex h-6 w-6 cursor-pointer items-center justify-center rounded-[5px] text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]';
  const quickButtonClass =
    'cursor-pointer rounded-[5px] px-2 py-0.5 text-[11px] text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]';

  return (
    <div
      ref={panelRef}
      role="dialog"
      aria-label={ariaLabel}
      style={style}
      className="z-[70] rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] p-2.5 shadow-[var(--sm-shadow-dialog)]"
    >
      <div className="mb-2 flex items-center justify-between gap-1">
        <div className="flex items-center gap-0.5">
          <button
            type="button"
            aria-label="上一年"
            onClick={() => onStepYear(-1)}
            className={cn(navButtonClass, 'text-[10px] font-medium')}
          >
            «
          </button>
          <button
            type="button"
            aria-label="上个月"
            onClick={() => onStepMonth(-1)}
            className={navButtonClass}
          >
            <ChevronIcon direction="left" size={13} />
          </button>
        </div>
        <span className="sm-mono text-[12px] font-semibold text-[var(--sm-text)]">
          {viewYear} 年 {viewMonth} 月
        </span>
        <div className="flex items-center gap-0.5">
          <button
            type="button"
            aria-label="下个月"
            onClick={() => onStepMonth(1)}
            className={navButtonClass}
          >
            <ChevronIcon direction="right" size={13} />
          </button>
          <button
            type="button"
            aria-label="下一年"
            onClick={() => onStepYear(1)}
            className={cn(navButtonClass, 'text-[10px] font-medium')}
          >
            »
          </button>
        </div>
      </div>

      <div className="mb-1 grid grid-cols-7 text-center text-[10.5px] text-[var(--sm-text-muted)]">
        {WEEKDAYS.map((day) => (
          <span key={day} className="py-0.5">
            {day}
          </span>
        ))}
      </div>

      <div className="grid min-h-[178px] grid-cols-7 content-start gap-0.5">
        {cells.map((cell) => {
          if (cell.day === null) return <span key={cell.key} className="h-7" />;
          const iso = formatIsoDate(viewYear, viewMonth, cell.day);
          const selected = iso === value;
          const isToday = iso === todayIso;
          return (
            <button
              key={cell.key}
              type="button"
              onClick={() => onSelect(iso)}
              className={cn(
                'sm-mono flex h-7 w-full cursor-pointer items-center justify-center rounded-[6px] text-[11.5px] transition-colors',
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
        <div className="flex items-center gap-0.5">
          <button type="button" onClick={() => onSelect(todayIso)} className={quickButtonClass}>
            今天
          </button>
          <button type="button" onClick={() => onSelect(tomorrowIso)} className={quickButtonClass}>
            明天
          </button>
          <button type="button" onClick={() => onSelect(nextWeekIso)} className={quickButtonClass}>
            一周后
          </button>
        </div>
        {value && onClear ? (
          <button type="button" onClick={onClear} className={quickButtonClass}>
            清除
          </button>
        ) : null}
      </div>
    </div>
  );
}
