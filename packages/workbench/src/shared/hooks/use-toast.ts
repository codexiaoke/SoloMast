import { create } from 'zustand';

export interface ToastPayload {
  id: number;
  message: string;
  actionLabel?: string;
  onAction?: () => void;
}

interface ToastState {
  current: ToastPayload | null;
  open: boolean;
  show: (message: string, options?: { actionLabel?: string; onAction?: () => void }) => void;
  dismiss: () => void;
}

let hideTimer: ReturnType<typeof setTimeout> | null = null;
let sequence = 1;

/** Local UI store powering non-blocking status feedback with optional undo callbacks. */
export const useToastStore = create<ToastState>((set) => ({
  current: null,
  open: false,
  show: (message, options) => {
    if (hideTimer) clearTimeout(hideTimer);
    sequence += 1;
    set({
      current: {
        id: sequence,
        message,
        actionLabel: options?.actionLabel,
        onAction: options?.onAction,
      },
      open: true,
    });
    hideTimer = setTimeout(() => {
      set({ open: false });
    }, 4000);
  },
  dismiss: () => {
    if (hideTimer) clearTimeout(hideTimer);
    set({ open: false });
  },
}));
