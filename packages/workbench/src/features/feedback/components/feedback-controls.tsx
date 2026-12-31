import { cn } from '../../../shared/lib/cn';

/** Consistent 36px form field classes matching `PopoverSelect fullWidth` pixel-for-pixel. */
export const FIELD_INPUT_CLS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] transition-colors hover:border-[var(--sm-border-hover)] focus:border-[var(--sm-focus-ring)] focus:outline-none';

export const FIELD_TEXTAREA_CLS =
  'w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[13px] leading-[1.55] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] transition-colors hover:border-[var(--sm-border-hover)] focus:border-[var(--sm-focus-ring)] focus:outline-none';

export interface SwitchControlProps {
  checked: boolean;
  onChange: (next: boolean) => void;
  label: string;
  description?: string;
  compact?: boolean;
  disabled?: boolean;
}

/** Custom tactile toggle switch replacing native browser checkboxes across dark and light modes. */
export function SwitchControl({
  checked,
  onChange,
  label,
  description,
  compact = false,
  disabled = false,
}: SwitchControlProps) {
  const track = (
    <span
      aria-hidden="true"
      className={cn(
        'relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border transition-colors',
        checked
          ? 'border-[var(--sm-tint-indigo-border)] bg-[var(--sm-tint-indigo-fg)]'
          : 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)]',
      )}
    >
      <span
        className={cn(
          'inline-block size-3.5 rounded-full bg-white shadow-sm transition-transform',
          checked ? 'translate-x-[18px]' : 'translate-x-[2px]',
        )}
      />
    </span>
  );

  if (compact) {
    return (
      <button
        type="button"
        role="switch"
        aria-checked={checked}
        disabled={disabled}
        onClick={() => onChange(!checked)}
        className="inline-flex min-h-[30px] cursor-pointer items-center gap-2 rounded-[var(--sm-radius-md)] px-1.5 text-[12.5px] font-medium text-[var(--sm-text)] transition-colors hover:bg-[var(--sm-bg-hover)] disabled:cursor-not-allowed disabled:opacity-50"
      >
        {track}
        <span>{label}</span>
      </button>
    );
  }

  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className="flex w-full cursor-pointer items-center justify-between gap-3 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3.5 py-2.5 text-left transition-colors hover:border-[var(--sm-border-hover)] disabled:cursor-not-allowed disabled:opacity-50"
    >
      <div className="min-w-0">
        <div className="text-[13px] font-medium text-[var(--sm-text)]">{label}</div>
        {description ? (
          <div className="mt-0.5 text-[11.5px] leading-[1.45] text-[var(--sm-text-muted)]">
            {description}
          </div>
        ) : null}
      </div>
      {track}
    </button>
  );
}
