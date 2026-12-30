import { create } from 'zustand';

/** Supported SoloMast color themes paired across theme.css and overrides.css. */
export type ThemeMode = 'dark' | 'light';

const THEME_STORAGE_KEY = 'solomast.theme';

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

function resolveInitialTheme(): ThemeMode {
  if (typeof window === 'undefined') return 'light';
  try {
    const saved = window.localStorage.getItem(THEME_STORAGE_KEY);
    if (saved === 'dark' || saved === 'light') {
      applyThemeAttribute(saved);
      return saved;
    }
  } catch {
    // Ignore storage read errors in restricted environments.
  }
  applyThemeAttribute('light');
  return 'light';
}

function persistTheme(theme: ThemeMode): void {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(THEME_STORAGE_KEY, theme);
  } catch {
    // Ignore storage write errors in restricted environments.
  }
}

/** Local client UI store governing active light/dark color theme with localStorage persistence. */
export const useThemeModeStore = create<ThemeModeState>((set, get) => ({
  theme: resolveInitialTheme(),
  setTheme: (theme) => {
    applyThemeAttribute(theme);
    persistTheme(theme);
    set({ theme });
  },
  toggleTheme: () => {
    const next: ThemeMode = get().theme === 'dark' ? 'light' : 'dark';
    applyThemeAttribute(next);
    persistTheme(next);
    set({ theme: next });
  },
}));
