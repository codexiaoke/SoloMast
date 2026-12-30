import {
  type AuthUser,
  bootstrapAdmin,
  getAuthMe,
  getBootstrapStatus,
  isUnauthorizedError,
  listWorkspaces,
  loginWithPassword,
  logout,
  type Workspace,
} from '@solomast/api-client';
import { useQueryClient } from '@tanstack/react-query';
import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';

import { useApiClient } from './api-context';
import { clearWorkspaceCache } from './query-client';

export type AuthStatus = 'loading' | 'needs_bootstrap' | 'unauthenticated' | 'authenticated';

export interface WorkspaceInfo {
  id: string;
  name: string;
  kind: 'personal' | 'team';
  version: string;
  panelEntry: string;
  pgStatus: string;
}

export interface BootstrapFormInput {
  username: string;
  password: string;
  displayName?: string;
  workspaceName?: string;
}

export interface PasswordLoginInput {
  username: string;
  password: string;
}

export interface WorkspaceContextValue {
  authStatus: AuthStatus;
  user: AuthUser | null;
  workspaces: Workspace[];
  workspace: WorkspaceInfo;
  authenticated: boolean;
  completeBootstrap: (input: BootstrapFormInput) => Promise<{ adminEntryPath: string }>;
  loginWithCredentials: (input: PasswordLoginInput) => Promise<void>;
  signOut: () => Promise<void>;
  switchWorkspace: (workspaceId: string) => void;
  refreshSession: () => Promise<void>;
}

const ACTIVE_WORKSPACE_KEY = 'solomast.activeWorkspaceId';

const PLACEHOLDER_WORKSPACE: WorkspaceInfo = {
  id: '',
  name: 'SoloMast',
  kind: 'personal',
  version: 'v1.0.0-dev',
  panelEntry: '/api/v1',
  pgStatus: 'PostgreSQL 17',
};

const WorkspaceContext = createContext<WorkspaceContextValue | null>(null);

function toWorkspaceInfo(ws: Workspace): WorkspaceInfo {
  return {
    id: ws.id,
    name: ws.name,
    kind: ws.kind,
    version: 'v1.0.0-dev',
    panelEntry: '/api/v1',
    pgStatus: 'PostgreSQL 17',
  };
}

function readStoredWorkspaceId(): string | null {
  try {
    return window.sessionStorage.getItem(ACTIVE_WORKSPACE_KEY);
  } catch {
    return null;
  }
}

function writeStoredWorkspaceId(id: string): void {
  try {
    window.sessionStorage.setItem(ACTIVE_WORKSPACE_KEY, id);
  } catch {
    // Ignore storage errors in restricted contexts.
  }
}

export interface WorkspaceProviderProps {
  /** Registers the global 401 handler so QueryCache can expire sessions cleanly. */
  registerUnauthorizedHandler?: (handler: () => void) => void;
  children: ReactNode;
}

/**
 * Owns real authentication bootstrap/session state and active workspace scope,
 * enforcing full TanStack Query cache eviction on sign-out, 401 expiry, or tenant switch.
 */
export function WorkspaceProvider({
  registerUnauthorizedHandler,
  children,
}: WorkspaceProviderProps) {
  const client = useApiClient();
  const queryClient = useQueryClient();

  const [authStatus, setAuthStatus] = useState<AuthStatus>('loading');
  const [user, setUser] = useState<AuthUser | null>(null);
  const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
  const [workspace, setWorkspace] = useState<WorkspaceInfo>(PLACEHOLDER_WORKSPACE);

  const authStatusRef = useRef<AuthStatus>(authStatus);
  authStatusRef.current = authStatus;

  const hydrateAuthenticatedSession = useCallback(async () => {
    // Run /auth/me and /workspaces concurrently to cut refresh latency to a single round-trip.
    const [me, listResp] = await Promise.all([getAuthMe({ client }), listWorkspaces({ client })]);
    const available = listResp.items.length > 0 ? listResp.items : [me.defaultWorkspace];
    const storedId = readStoredWorkspaceId();
    const chosen = available.find((ws) => ws.id === storedId) ?? me.defaultWorkspace;

    setUser(me.user);
    setWorkspaces(available);
    setWorkspace(toWorkspaceInfo(chosen));
    writeStoredWorkspaceId(chosen.id);
    setAuthStatus('authenticated');
  }, [client]);

  const refreshSession = useCallback(async () => {
    try {
      // Probe existing session first so authenticated refreshes complete in 1 RTT without
      // an extra bootstrap-status round-trip.
      await hydrateAuthenticatedSession();
    } catch (err) {
      if (isUnauthorizedError(err)) {
        try {
          const boot = await getBootstrapStatus({ client });
          setUser(null);
          setWorkspaces([]);
          setWorkspace(PLACEHOLDER_WORKSPACE);
          setAuthStatus(boot.bootstrapped ? 'unauthenticated' : 'needs_bootstrap');
          return;
        } catch {
          setUser(null);
          setWorkspaces([]);
          setAuthStatus('unauthenticated');
          return;
        }
      }
      // Keep unauthenticated state when panel is momentarily unreachable so user can retry on /login.
      setAuthStatus('unauthenticated');
    }
  }, [client, hydrateAuthenticatedSession]);

  // Probe bootstrap and existing HttpOnly session once on app mount.
  useEffect(() => {
    void refreshSession();
  }, [refreshSession]);

  const handleUnauthorized = useCallback(() => {
    if (authStatusRef.current !== 'authenticated') return;
    clearWorkspaceCache(queryClient);
    setUser(null);
    setWorkspaces([]);
    setAuthStatus('unauthenticated');
  }, [queryClient]);

  useEffect(() => {
    registerUnauthorizedHandler?.(handleUnauthorized);
  }, [handleUnauthorized, registerUnauthorizedHandler]);

  const completeBootstrap = useCallback(
    async (input: BootstrapFormInput) => {
      const res = await bootstrapAdmin({
        client,
        body: {
          username: input.username.trim(),
          password: input.password,
          displayName: input.displayName?.trim() || undefined,
          workspaceName: input.workspaceName?.trim() || undefined,
        },
      });
      clearWorkspaceCache(queryClient);
      setUser(res.user);
      setWorkspaces([res.defaultWorkspace]);
      setWorkspace(toWorkspaceInfo(res.defaultWorkspace));
      writeStoredWorkspaceId(res.defaultWorkspace.id);
      setAuthStatus('authenticated');
      return { adminEntryPath: res.adminEntryPath };
    },
    [client, queryClient],
  );

  const loginWithCredentials = useCallback(
    async (input: PasswordLoginInput) => {
      const res = await loginWithPassword({
        client,
        body: {
          username: input.username.trim(),
          password: input.password,
        },
      });
      if (res.status === 'totp_required') {
        throw new Error('该账号已开启 6 位 TOTP 双因素验证，前端 TOTP 验证界面将在后续阶段接入。');
      }
      clearWorkspaceCache(queryClient);
      await hydrateAuthenticatedSession();
    },
    [client, hydrateAuthenticatedSession, queryClient],
  );

  const signOut = useCallback(async () => {
    try {
      await logout({ client });
    } catch {
      // Clear local session state even if the cookie was already expired server-side.
    }
    clearWorkspaceCache(queryClient);
    setUser(null);
    setWorkspaces([]);
    setAuthStatus('unauthenticated');
  }, [client, queryClient]);

  const switchWorkspace = useCallback(
    (nextWorkspaceId: string) => {
      const next = workspaces.find((ws) => ws.id === nextWorkspaceId);
      if (!next || next.id === workspace.id) return;
      // Evict the outgoing tenant cache tree before activating the next workspace scope.
      clearWorkspaceCache(queryClient, workspace.id);
      setWorkspace(toWorkspaceInfo(next));
      writeStoredWorkspaceId(next.id);
    },
    [queryClient, workspace.id, workspaces],
  );

  const value = useMemo<WorkspaceContextValue>(
    () => ({
      authStatus,
      user,
      workspaces,
      workspace,
      authenticated: authStatus === 'authenticated',
      completeBootstrap,
      loginWithCredentials,
      signOut,
      switchWorkspace,
      refreshSession,
    }),
    [
      authStatus,
      completeBootstrap,
      loginWithCredentials,
      refreshSession,
      signOut,
      switchWorkspace,
      user,
      workspace,
      workspaces,
    ],
  );

  return <WorkspaceContext.Provider value={value}>{children}</WorkspaceContext.Provider>;
}

/** Returns active workspace and auth context; throws if invoked outside WorkbenchApp. */
export function useWorkspace(): WorkspaceContextValue {
  const ctx = useContext(WorkspaceContext);
  if (!ctx) {
    throw new Error('useWorkspace must be used inside WorkspaceProvider.');
  }
  return ctx;
}
