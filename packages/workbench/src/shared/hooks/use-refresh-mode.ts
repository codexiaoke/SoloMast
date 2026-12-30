import { create } from 'zustand';

/** Five per-device real-time refresh preferences defined in PRD 8.13. */
export type RefreshMode = 'realtime' | 'standard' | 'low_data' | 'background' | 'manual';

export interface RefreshModeOption {
  id: RefreshMode;
  label: string;
  description: string;
  tone: 'ok' | 'accent' | 'warn' | 'neutral';
}

/** Metadata for rendering the per-device refresh mode selector. */
export const REFRESH_MODE_OPTIONS: readonly RefreshModeOption[] = [
  { id: 'realtime', label: '实时', description: '每秒推送任务进度、日志与告警', tone: 'ok' },
  {
    id: 'standard',
    label: '标准',
    description: '每 5 秒同步状态，推荐日常桌面使用',
    tone: 'accent',
  },
  { id: 'low_data', label: '省流', description: '30 秒轮询，减少移动网络流量消耗', tone: 'warn' },
  {
    id: 'background',
    label: '后台',
    description: '切后台暂停拉取，仅保留关键审批提醒',
    tone: 'neutral',
  },
  { id: 'manual', label: '手动', description: '仅在手动点击刷新时更新列表', tone: 'neutral' },
];

interface RefreshModeState {
  mode: RefreshMode;
  setMode: (mode: RefreshMode) => void;
}

/** Local client UI store for per-device real-time refresh throttling. */
export const useRefreshModeStore = create<RefreshModeState>((set) => ({
  mode: 'standard',
  setMode: (mode) => set({ mode }),
}));
