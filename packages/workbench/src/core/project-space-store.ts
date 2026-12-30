import { useMemo } from 'react';
import { create } from 'zustand';

import {
  createDefaultEnabledModules,
  createMinimalEnabledModules,
  type LocalProjectSource,
  type LocalSourceSyncState,
  type PinnedDecisionDraft,
  PROJECT_MODULES_META,
  type ProjectHealth,
  type ProjectModuleKey,
  type ProjectSpaceConfig,
} from './project-space-types';

const STORAGE_KEY = 'solomast.project-space-prototype.v1';

function buildDefaultConfig(): ProjectSpaceConfig {
  return {
    enabledModules: createDefaultEnabledModules(),
    health: 'on_track',
    pinnedFocus: false,
    nextStep: '',
    blocker: '',
    devCommand: 'pnpm dev:web',
    previewUrl: '',
    announcement: '',
    pinnedDecisions: [],
    environments: [],
    tags: ['全栈', 'v1.0'],
    localSources: [],
  };
}

function loadPersistedConfigs(): Record<string, ProjectSpaceConfig> {
  if (typeof window === 'undefined') return {};
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return {};
    const parsed = JSON.parse(raw) as Record<string, ProjectSpaceConfig>;
    return parsed && typeof parsed === 'object' ? parsed : {};
  } catch {
    return {};
  }
}

function persistConfigs(configs: Record<string, ProjectSpaceConfig>): void {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(configs));
  } catch {
    // Ignore storage quota errors in prototype mode.
  }
}

interface ProjectSpaceStoreState {
  configs: Record<string, ProjectSpaceConfig>;
  getConfig: (projectId: string) => ProjectSpaceConfig;
  toggleModule: (projectId: string, moduleKey: ProjectModuleKey) => void;
  applyModulePreset: (projectId: string, preset: 'standard' | 'minimal') => void;
  setHealth: (projectId: string, health: ProjectHealth) => void;
  togglePinnedFocus: (projectId: string) => void;
  updateOverviewMeta: (
    projectId: string,
    patch: Partial<
      Pick<
        ProjectSpaceConfig,
        'nextStep' | 'blocker' | 'devCommand' | 'previewUrl' | 'announcement' | 'tags'
      >
    >,
  ) => void;
  addPinnedDecision: (projectId: string, input: { title: string; reason: string }) => void;
  removePinnedDecision: (projectId: string, decisionId: string) => void;
  addLocalSource: (projectId: string, input: Omit<LocalProjectSource, 'id' | 'updatedAt'>) => void;
  updateLocalSourceSync: (
    projectId: string,
    sourceId: string,
    syncState: LocalSourceSyncState,
    syncNote?: string,
  ) => void;
  removeLocalSource: (projectId: string, sourceId: string) => void;
}

const REQUIRED_MODULES = new Set(PROJECT_MODULES_META.filter((m) => m.required).map((m) => m.key));

function updateProjectConfig(
  configs: Record<string, ProjectSpaceConfig>,
  projectId: string,
  updater: (prev: ProjectSpaceConfig) => ProjectSpaceConfig,
): Record<string, ProjectSpaceConfig> {
  const current = configs[projectId] ?? buildDefaultConfig();
  const next = {
    ...configs,
    [projectId]: updater(current),
  };
  persistConfigs(next);
  return next;
}

/**
 * Local persistent Zustand store backing per-project module toggles, overview cards,
 * and editable sources during the frontend prototype phase.
 */
export const useProjectSpaceStore = create<ProjectSpaceStoreState>((set, get) => ({
  configs: loadPersistedConfigs(),

  getConfig: (projectId) => {
    const existing = get().configs[projectId];
    if (existing) {
      return {
        ...buildDefaultConfig(),
        ...existing,
        enabledModules: {
          ...createDefaultEnabledModules(),
          ...existing.enabledModules,
        },
      };
    }
    return buildDefaultConfig();
  },

  toggleModule: (projectId, moduleKey) => {
    if (REQUIRED_MODULES.has(moduleKey)) return;
    set((state) => ({
      configs: updateProjectConfig(state.configs, projectId, (prev) => ({
        ...prev,
        enabledModules: {
          ...prev.enabledModules,
          [moduleKey]: !prev.enabledModules[moduleKey],
        },
      })),
    }));
  },

  applyModulePreset: (projectId, preset) => {
    set((state) => ({
      configs: updateProjectConfig(state.configs, projectId, (prev) => ({
        ...prev,
        enabledModules:
          preset === 'minimal' ? createMinimalEnabledModules() : createDefaultEnabledModules(),
      })),
    }));
  },

  setHealth: (projectId, health) => {
    set((state) => ({
      configs: updateProjectConfig(state.configs, projectId, (prev) => ({
        ...prev,
        health,
      })),
    }));
  },

  togglePinnedFocus: (projectId) => {
    set((state) => ({
      configs: updateProjectConfig(state.configs, projectId, (prev) => ({
        ...prev,
        pinnedFocus: !prev.pinnedFocus,
      })),
    }));
  },

  updateOverviewMeta: (projectId, patch) => {
    set((state) => ({
      configs: updateProjectConfig(state.configs, projectId, (prev) => ({
        ...prev,
        ...patch,
      })),
    }));
  },

  addPinnedDecision: (projectId, input) => {
    const id = `dec_${Date.now().toString(36)}`;
    const date = new Date().toISOString().slice(5, 10);
    set((state) => ({
      configs: updateProjectConfig(state.configs, projectId, (prev) => ({
        ...prev,
        pinnedDecisions: [
          {
            id,
            title: input.title,
            reason: input.reason,
            date,
          } satisfies PinnedDecisionDraft,
          ...prev.pinnedDecisions,
        ],
      })),
    }));
  },

  removePinnedDecision: (projectId, decisionId) => {
    set((state) => ({
      configs: updateProjectConfig(state.configs, projectId, (prev) => ({
        ...prev,
        pinnedDecisions: prev.pinnedDecisions.filter((d) => d.id !== decisionId),
      })),
    }));
  },

  addLocalSource: (projectId, input) => {
    const id = `src_local_${Date.now().toString(36)}`;
    const nowLabel = new Date().toLocaleTimeString('zh-CN', {
      hour: '2-digit',
      minute: '2-digit',
    });
    set((state) => ({
      configs: updateProjectConfig(state.configs, projectId, (prev) => ({
        ...prev,
        localSources: [
          {
            ...input,
            id,
            updatedAt: `刚刚 (${nowLabel})`,
          },
          ...prev.localSources,
        ],
      })),
    }));
  },

  updateLocalSourceSync: (projectId, sourceId, syncState, syncNote) => {
    set((state) => ({
      configs: updateProjectConfig(state.configs, projectId, (prev) => ({
        ...prev,
        localSources: prev.localSources.map((src) =>
          src.id === sourceId
            ? {
                ...src,
                syncState,
                syncNote: syncNote ?? src.syncNote,
                updatedAt: '刚刚更新',
              }
            : src,
        ),
      })),
    }));
  },

  removeLocalSource: (projectId, sourceId) => {
    set((state) => ({
      configs: updateProjectConfig(state.configs, projectId, (prev) => ({
        ...prev,
        localSources: prev.localSources.filter((src) => src.id !== sourceId),
      })),
    }));
  },
}));

/**
 * Memoized selector hook returning a referentially stable ProjectSpaceConfig for projectId.
 */
export function useProjectSpaceConfig(projectId: string): ProjectSpaceConfig {
  const stored = useProjectSpaceStore((s) => s.configs[projectId]);
  return useMemo(() => {
    const base = buildDefaultConfig();
    if (!stored) return base;
    return {
      ...base,
      ...stored,
      enabledModules: {
        ...base.enabledModules,
        ...stored.enabledModules,
      },
    };
  }, [stored]);
}
