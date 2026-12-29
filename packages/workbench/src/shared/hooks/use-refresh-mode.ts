import { create } from 'zustand';

/** Five per-device real-time refresh preferences defined in PRD 8.13. */
export type RefreshMode = 'realtime' | 'standard' | 'low_data' | 'background' | 'manual';

interface RefreshModeState {
  mode: RefreshMode;
  setMode: (mode: RefreshMode) => void;
}

/** Local client UI store for per-device real-time refresh throttling. */
export const useRefreshModeStore = create<RefreshModeState>((set) => ({
  mode: 'standard',
  setMode: (mode) => set({ mode }),
}));
