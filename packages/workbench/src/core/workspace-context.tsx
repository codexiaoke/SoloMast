import { useQueryClient } from '@tanstack/react-query';
import { createContext, type ReactNode, useCallback, useContext, useMemo, useState } from 'react';

import { clearWorkspaceCache } from './query-client';

export interface WorkspaceInfo {
  id: string;
  name: string;
  version: string;
  panelEntry: string;
  pgStatus: string;
}

export interface WorkspaceContextValue {
  workspace: WorkspaceInfo;
  authenticated: boolean;
  signIn: (trustedDevice: boolean) => void;
  signOut: () => void;
  switchWorkspace: (next: WorkspaceInfo) => void;
}

const DEFAULT_WORKSPACE: WorkspaceInfo = {
  id: 'wks_01j8k2a0',
  name: '小克的个人空间',
  version: 'v1.0.0-rc1',
  panelEntry: '/s/8k4m-9x2p',
  pgStatus: 'PostgreSQL 17 · 正常',
};

const WorkspaceContext = createContext<WorkspaceContextValue | null>(null);

/** Provides active workspace identity and enforces full query-cache eviction on auth/workspace changes. */
export function WorkspaceProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const [workspace, setWorkspace] = useState<WorkspaceInfo>(DEFAULT_WORKSPACE);
  const [authenticated, setAuthenticated] = useState(true);

  const signIn = useCallback((_trustedDevice: boolean) => {
    setAuthenticated(true);
  }, []);

  const signOut = useCallback(() => {
    // Evict all tenant-scoped cached queries on sign-out to prevent cross-session bleed.
    clearWorkspaceCache(queryClient);
    setAuthenticated(false);
  }, [queryClient]);

  const switchWorkspace = useCallback(
    (next: WorkspaceInfo) => {
      // Clear previous workspace cache tree before activating the next tenant scope.
      clearWorkspaceCache(queryClient, workspace.id);
      setWorkspace(next);
    },
    [queryClient, workspace.id],
  );

  const value = useMemo<WorkspaceContextValue>(
    () => ({ workspace, authenticated, signIn, signOut, switchWorkspace }),
    [workspace, authenticated, signIn, signOut, switchWorkspace],
  );

  return <WorkspaceContext.Provider value={value}>{children}</WorkspaceContext.Provider>;
}

/** Returns active workspace context; throws if invoked outside WorkbenchApp. */
export function useWorkspace(): WorkspaceContextValue {
  const ctx = useContext(WorkspaceContext);
  if (!ctx) {
    throw new Error('useWorkspace must be used inside WorkspaceProvider.');
  }
  return ctx;
}
