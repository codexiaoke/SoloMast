import { create } from 'zustand';

/** Supported SoloMast color themes paired across theme.css and overrides.css. */
export type ThemeMode = 'dark' | 'light';

interface ThemeModeState {
  theme: ThemeMode;
  setTheme: (theme: ThemeMode) => void;
  toggleTheme: () => void;
}

function applyThemeAttribute(theme: ThemeMode): void {
  if (typeof document !== 'undefined') {
    document.documentElement.dataset.theme = theme;
  }
}

/** Local client UI store governing active dark/light color theme. */
export const useThemeModeStore = create<ThemeModeState>((set, get) => ({
  theme: 'dark',
  setTheme: (theme) => {
    applyThemeAttribute(theme);
    set({ theme });
  },
  toggleTheme: () => {
    const next: ThemeMode = get().theme === 'dark' ? 'light' : 'dark';
    applyThemeAttribute(next);
    set({ theme: next });
  },
}));
