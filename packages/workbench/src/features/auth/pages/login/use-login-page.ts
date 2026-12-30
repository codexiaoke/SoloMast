import { formatApiError } from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useEffect, useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { useThemeModeStore } from '../../../../shared/hooks/use-theme-mode';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { bootstrapSchema, loginSchema } from '../../model/schema';

export interface AuthFormErrors {
  username?: string;
  password?: string;
  displayName?: string;
  workspaceName?: string;
  submit?: string;
}

/**
 * Orchestrates real panel Bootstrap (empty DB) and username+password sign-in.
 * Six-digit TOTP verification UI is intentionally deferred to a later milestone.
 */
export function useLoginPage() {
  const { authStatus, workspace, completeBootstrap, loginWithCredentials } = useWorkspace();
  const { theme, toggleTheme } = useThemeModeStore();
  const navigate = useNavigate();
  const dismissToast = useToastStore((s) => s.dismiss);
  const showToast = useToastStore((s) => s.show);

  const isBootstrap = authStatus === 'needs_bootstrap';

  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [workspaceName, setWorkspaceName] = useState('个人工作台');
  const [submitting, setSubmitting] = useState(false);
  const [errors, setErrors] = useState<AuthFormErrors>({});

  // Dismiss any residual console toast when entering the standalone auth gate.
  useEffect(() => {
    dismissToast();
  }, [dismissToast]);

  // Redirect into the console immediately once a valid session is active.
  useEffect(() => {
    if (authStatus === 'authenticated') {
      void navigate({ to: '/', replace: true });
    }
  }, [authStatus, navigate]);

  const handleSubmit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (submitting) return;

    if (isBootstrap) {
      const parsed = bootstrapSchema.safeParse({
        username,
        password,
        displayName,
        workspaceName,
      });
      if (!parsed.success) {
        const flat = parsed.error.flatten().fieldErrors;
        setErrors({
          username: flat.username?.[0],
          password: flat.password?.[0],
          displayName: flat.displayName?.[0],
          workspaceName: flat.workspaceName?.[0],
        });
        return;
      }

      setErrors({});
      setSubmitting(true);
      try {
        const res = await completeBootstrap(parsed.data);
        showToast(`管理员初始化完成，安全入口路径：/entry/${res.adminEntryPath}`);
        void navigate({ to: '/', replace: true });
      } catch (err) {
        setErrors({ submit: formatApiError(err, '初始化管理员失败，请检查后端日志。') });
      } finally {
        setSubmitting(false);
      }
      return;
    }

    const parsed = loginSchema.safeParse({ username, password });
    if (!parsed.success) {
      const flat = parsed.error.flatten().fieldErrors;
      setErrors({
        username: flat.username?.[0],
        password: flat.password?.[0],
      });
      return;
    }

    setErrors({});
    setSubmitting(true);
    try {
      await loginWithCredentials(parsed.data);
      showToast('已建立安全会话，欢迎回到 SoloMast');
      void navigate({ to: '/', replace: true });
    } catch (err) {
      setErrors({ submit: formatApiError(err, '登录失败，请核对用户名与密码。') });
    } finally {
      setSubmitting(false);
    }
  };

  return {
    authStatus,
    isBootstrap,
    workspace,
    theme,
    toggleTheme,
    username,
    setUsername,
    password,
    setPassword,
    displayName,
    setDisplayName,
    workspaceName,
    setWorkspaceName,
    submitting,
    errors,
    handleSubmit,
  };
}
