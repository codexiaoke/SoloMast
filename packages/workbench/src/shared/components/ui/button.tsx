import type { ButtonHTMLAttributes } from 'react';

import { cn } from '../../lib/cn';

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  /** Visual prominence tier following SoloMast monochrome CTA discipline. */
  variant?: 'primary' | 'secondary' | 'ghost' | 'danger-outline';
  /** Ergonomic button height preset (`lg` enforces mobile 42px touch target). */
  size?: 'sm' | 'md' | 'lg';
}

const VARIANT_CLASSES: Record<NonNullable<ButtonProps['variant']>, string> = {
  primary:
    'border border-transparent bg-[var(--sm-cta-bg)] text-[var(--sm-cta-fg)] shadow-[0_1px_2px_rgba(0,0,0,0.2)] hover:bg-[var(--sm-cta-hover)]',
  secondary:
    'border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)] text-[var(--sm-text)] shadow-[var(--sm-rim-top)] hover:border-[var(--sm-border-hover)] hover:bg-[var(--sm-bg-selected)]',
  ghost:
    'border border-transparent bg-transparent text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
  'danger-outline':
    'border border-[var(--sm-tint-coral-border)] bg-[var(--sm-tint-coral-bg)] text-[var(--sm-tint-coral-fg)] hover:brightness-110',
};

const SIZE_CLASSES: Record<NonNullable<ButtonProps['size']>, string> = {
  sm: 'min-h-[26px] gap-1.5 rounded-[var(--sm-radius-md)] px-2.5 text-[12px] leading-none',
  md: 'min-h-[30px] gap-1.5 rounded-[var(--sm-radius-md)] px-3 text-[12.5px] leading-none',
  lg: 'min-h-[42px] gap-2 rounded-[var(--sm-radius-lg)] px-4 text-[13px] leading-none',
};

/** Semantic button primitive styled strictly through --sm-* theme tokens. */
export function Button({
  variant = 'primary',
  size = 'md',
  className,
  type = 'button',
  ...props
}: ButtonProps) {
  return (
    <button
      type={type}
      className={cn(
        'sm-pressable inline-flex cursor-pointer items-center justify-center whitespace-nowrap font-medium disabled:cursor-not-allowed disabled:opacity-45',
        VARIANT_CLASSES[variant],
        SIZE_CLASSES[size],
        className,
      )}
      {...props}
    />
  );
}

export interface IconButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  /** Required accessible label describing the icon-only button action. */
  label: string;
  active?: boolean;
  size?: 'sm' | 'md';
}

/** Compact square icon button meeting minimum interactive target dimensions. */
export function IconButton({
  label,
  active = false,
  size = 'md',
  className,
  type = 'button',
  ...props
}: IconButtonProps) {
  return (
    <button
      type={type}
      aria-label={label}
      title={label}
      className={cn(
        'sm-pressable inline-flex cursor-pointer items-center justify-center rounded-[var(--sm-radius-md)] border border-transparent text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)] disabled:cursor-not-allowed disabled:opacity-45',
        size === 'sm' ? 'h-7 w-7' : 'h-8 w-8',
        active &&
          'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-selected)] text-[var(--sm-text)]',
        className,
      )}
      {...props}
    />
  );
}
