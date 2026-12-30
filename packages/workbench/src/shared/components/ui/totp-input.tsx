import { Fragment, useRef } from 'react';

import { cn } from '../../lib/cn';

const DIGIT_SLOTS = [0, 1, 2, 3, 4, 5] as const;

export interface TotpCodeInputProps {
  /** Current 0..6 digit numeric string. */
  value: string;
  /** Emits the updated sanitized digit string whenever the user types or pastes. */
  onChange: (next: string) => void;
  /** Optional invalid highlight state controlled by Zod or approval validation. */
  invalid?: boolean;
  /** Compact mode fits inside split approval drawers without overflowing. */
  compact?: boolean;
  /** Accessible group label for assistive technologies. */
  ariaLabel?: string;
}

/** 3+3 split six-digit TOTP authenticator input with keyboard navigation and full paste support. */
export function TotpCodeInput({
  value,
  onChange,
  invalid = false,
  compact = false,
  ariaLabel = '6 位动态验证码',
}: TotpCodeInputProps) {
  const inputRefs = useRef<Array<HTMLInputElement | null>>([]);
  const cleanDigits = value.replace(/\D/g, '').slice(0, 6);

  const focusSlot = (index: number) => {
    const clamped = Math.max(0, Math.min(5, index));
    inputRefs.current[clamped]?.focus();
    inputRefs.current[clamped]?.select();
  };

  const setDigitAt = (index: number, raw: string) => {
    const digits = raw.replace(/\D/g, '');
    if (!digits) {
      const chars = cleanDigits.padEnd(6, ' ').split('');
      chars[index] = '';
      onChange(chars.join('').replace(/\s+/g, ''));
      return;
    }

    if (digits.length > 1) {
      const merged = (cleanDigits.slice(0, index) + digits).slice(0, 6);
      onChange(merged);
      focusSlot(Math.min(5, merged.length));
      return;
    }

    const chars = Array.from({ length: 6 }, (_, i) => cleanDigits[i] ?? '');
    chars[index] = digits;
    const next = chars.join('').slice(0, 6);
    onChange(next);
    if (index < 5) {
      focusSlot(index + 1);
    }
  };

  return (
    <fieldset aria-label={ariaLabel} className="m-0 flex items-center gap-1.5 border-0 p-0">
      {DIGIT_SLOTS.map((slot) => {
        const digit = cleanDigits[slot] ?? '';
        return (
          <Fragment key={slot}>
            {slot === 3 ? (
              <span
                aria-hidden="true"
                className="select-none px-0.5 text-[14px] font-medium text-[var(--sm-text-muted)]"
              >
                –
              </span>
            ) : null}
            <input
              ref={(node) => {
                inputRefs.current[slot] = node;
              }}
              type="text"
              inputMode="numeric"
              autoComplete={slot === 0 ? 'one-time-code' : 'off'}
              maxLength={6}
              value={digit}
              aria-label={`验证码第 ${slot + 1} 位`}
              aria-invalid={invalid || undefined}
              onChange={(event) => setDigitAt(slot, event.target.value)}
              onKeyDown={(event) => {
                if (event.key === 'Backspace' && !digit && slot > 0) {
                  event.preventDefault();
                  const chars = Array.from({ length: 6 }, (_, i) => cleanDigits[i] ?? '');
                  chars[slot - 1] = '';
                  onChange(chars.join(''));
                  focusSlot(slot - 1);
                } else if (event.key === 'ArrowLeft' && slot > 0) {
                  event.preventDefault();
                  focusSlot(slot - 1);
                } else if (event.key === 'ArrowRight' && slot < 5) {
                  event.preventDefault();
                  focusSlot(slot + 1);
                }
              }}
              onPaste={(event) => {
                event.preventDefault();
                const pasted = event.clipboardData.getData('text').replace(/\D/g, '').slice(0, 6);
                if (!pasted) return;
                onChange(pasted);
                focusSlot(Math.min(5, pasted.length));
              }}
              className={cn(
                'sm-mono rounded-[var(--sm-radius-md)] border bg-[var(--sm-bg-well)] text-center font-semibold text-[var(--sm-text)] transition-colors focus:border-[var(--sm-focus-ring)] focus:bg-[var(--sm-bg-stage)]',
                compact ? 'h-9 w-8 text-[14px]' : 'h-11 w-10 text-[16px]',
                invalid
                  ? 'sm-input-invalid border-[var(--sm-tint-coral-border)]'
                  : 'border-[var(--sm-hairline-strong)]',
              )}
            />
          </Fragment>
        );
      })}
    </fieldset>
  );
}
