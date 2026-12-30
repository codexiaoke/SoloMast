import { type ReactNode, useEffect, useRef } from 'react';

import { useToastStore } from '../../hooks/use-toast';
import { cn } from '../../lib/cn';
import { CloseIcon } from '../icons/glyphs';
import { IconButton } from './button';

function useNativeDialog(
  dialogRef: React.RefObject<HTMLDialogElement | null>,
  open: boolean,
  onClose: () => void,
) {
  // Synchronize React open state with native <dialog> top-layer showModal/close lifecycle.
  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (open && !dialog.open) {
      dialog.showModal();
    } else if (!open && dialog.open) {
      dialog.close();
    }
  }, [dialogRef, open]);

  // Native dismiss requests can also come from the platform back action.
  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    const handleCancel = (event: Event) => {
      event.preventDefault();
      onClose();
    };
    dialog.addEventListener('cancel', handleCancel);
    return () => dialog.removeEventListener('cancel', handleCancel);
  }, [dialogRef, onClose]);

  return (event: React.KeyboardEvent<HTMLDialogElement>) => {
    if (event.key !== 'Escape') return;
    // Suppress the browser's second dismiss request after React removes the topmost dialog.
    event.preventDefault();
    event.stopPropagation();
    onClose();
  };
}

export interface DrawerProps {
  open: boolean;
  onClose: () => void;
  title: string;
  subtitle?: string;
  footer?: ReactNode;
  children: ReactNode;
  side?: 'right' | 'left';
  className?: string;
}

/** Accessible top-layer slide-over drawer built on native <dialog> with smooth transitions. */
export function Drawer({
  open,
  onClose,
  title,
  subtitle,
  footer,
  children,
  side = 'right',
  className,
}: DrawerProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const onKeyDown = useNativeDialog(dialogRef, open, onClose);

  return (
    <dialog
      ref={dialogRef}
      aria-label={title}
      onKeyDown={onKeyDown}
      onClick={(event) => {
        if (event.target === dialogRef.current) onClose();
      }}
      className={cn(side === 'left' ? 'sm-dialog-nav' : 'sm-dialog-drawer', className)}
    >
      <div className="flex h-full min-h-0 flex-col">
        <header className="flex shrink-0 items-start justify-between gap-3 border-b border-[var(--sm-hairline)] px-4 py-3">
          <div className="min-w-0">
            <h2 className="truncate text-[14px] font-semibold text-[var(--sm-text)]">{title}</h2>
            {subtitle ? (
              <p className="mt-0.5 truncate text-[11.5px] text-[var(--sm-text-muted)]">
                {subtitle}
              </p>
            ) : null}
          </div>
          <IconButton label="关闭抽屉" size="sm" onClick={onClose}>
            <CloseIcon size={14} />
          </IconButton>
        </header>

        <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-4 py-4 [&>*]:shrink-0">
          {children}
        </div>

        {footer ? (
          <footer className="flex shrink-0 items-center justify-between gap-2 border-t border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-4 py-3">
            {footer}
          </footer>
        ) : null}
      </div>
    </dialog>
  );
}

export interface ModalProps {
  open: boolean;
  onClose: () => void;
  title: string;
  subtitle?: string;
  footer?: ReactNode;
  children: ReactNode;
  className?: string;
}

/** Accessible centered modal dialog built on native <dialog> with focus management. */
export function Modal({ open, onClose, title, subtitle, footer, children, className }: ModalProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const onKeyDown = useNativeDialog(dialogRef, open, onClose);

  return (
    <dialog
      ref={dialogRef}
      aria-label={title}
      onKeyDown={onKeyDown}
      onClick={(event) => {
        if (event.target === dialogRef.current) onClose();
      }}
      className={cn('sm-dialog-modal', className)}
    >
      <div className="flex max-h-[calc(100dvh-48px)] min-h-0 flex-col">
        <header className="flex shrink-0 items-start justify-between gap-3 border-b border-[var(--sm-hairline)] px-5 py-4">
          <div className="min-w-0 space-y-0.5">
            <h2 className="text-[15px] font-semibold tracking-[-0.01em] text-[var(--sm-text)]">
              {title}
            </h2>
            {subtitle ? (
              <p className="text-[12px] leading-[1.45] text-[var(--sm-text-muted)]">{subtitle}</p>
            ) : null}
          </div>
          <IconButton label="关闭弹窗" size="sm" onClick={onClose}>
            <CloseIcon size={14} />
          </IconButton>
        </header>

        <div className="min-h-0 flex-1 overflow-y-auto px-5 py-5">{children}</div>

        {footer ? (
          <footer className="flex shrink-0 items-center justify-end gap-2.5 border-t border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-5 py-3.5">
            {footer}
          </footer>
        ) : null}
      </div>
    </dialog>
  );
}

/** Global floating toast bar displaying non-blocking status and reversible undo triggers. */
export function ToastViewport() {
  const { current, open, dismiss } = useToastStore();

  if (!open || !current) return null;

  return (
    <div
      role="status"
      aria-live="polite"
      className="pointer-events-none fixed inset-x-0 bottom-16 z-50 flex justify-center px-4 md:bottom-5"
    >
      <div className="pointer-events-auto flex max-w-md items-center gap-3 rounded-[var(--sm-radius-lg)] border border-[var(--sm-toast-border)] bg-[var(--sm-toast-bg)] px-3.5 py-2.5 text-[12.5px] text-[var(--sm-toast-fg)] shadow-[var(--sm-shadow-dialog)]">
        <span className="leading-[1.4]">{current.message}</span>
        {current.actionLabel && current.onAction ? (
          <button
            type="button"
            onClick={() => {
              current.onAction?.();
              dismiss();
            }}
            className="shrink-0 cursor-pointer rounded px-1.5 py-0.5 text-[12px] font-semibold text-[var(--sm-toast-action)] hover:underline"
          >
            {current.actionLabel}
          </button>
        ) : null}
      </div>
    </div>
  );
}
