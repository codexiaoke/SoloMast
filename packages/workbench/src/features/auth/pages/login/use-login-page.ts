import { useNavigate } from '@tanstack/react-router';
import { useEffect, useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { useThemeModeStore } from '../../../../shared/hooks/use-theme-mode';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { credentialsSchema, recoverySchema, totpSchema } from '../../model/schema';

export type AuthStep = 'credentials' | 'totp';

/** Manages SoloMast two-step HTTPS login, TOTP / recovery code validation, and session entry. */
export function useLoginPage() {
  const { workspace, signIn } = useWorkspace();
  const { theme, toggleTheme } = useThemeModeStore();
  const navigate = useNavigate();
  const dismissToast = useToastStore((s) => s.dismiss);
  const showToast = useToastStore((s) => s.show);

  const [step, setStep] = useState<AuthStep>('credentials');
  const [account, setAccount] = useState('xiaoke@solomast.local');
  const [password, setPassword] = useState('••••••••••••');
  const [totpCode, setTotpCode] = useState('');
  const [useRecovery, setUseRecovery] = useState(false);
  const [recoveryCode, setRecoveryCode] = useState('');
  const [trustedDevice, setTrustedDevice] = useState(true);
  const [errors, setErrors] = useState<{ account?: string; password?: string; verify?: string }>(
    {},
  );

  // Dismiss any residual console toast when entering the standalone security login gate.
  useEffect(() => {
    dismissToast();
  }, [dismissToast]);

  const submitStep1 = (event: React.FormEvent) => {
    event.preventDefault();
    const parsed = credentialsSchema.safeParse({ account, password });
    if (!parsed.success) {
      const flat = parsed.error.flatten().fieldErrors;
      setErrors({ account: flat.account?.[0], password: flat.password?.[0] });
      return;
    }
    setErrors({});
    setStep('totp');
  };

  const submitStep2 = (event: React.FormEvent) => {
    event.preventDefault();
    if (useRecovery) {
      const parsed = recoverySchema.safeParse({ recoveryCode });
      if (!parsed.success) {
        setErrors({ verify: parsed.error.flatten().fieldErrors.recoveryCode?.[0] });
        return;
      }
    } else {
      const parsed = totpSchema.safeParse({ code: totpCode });
      if (!parsed.success) {
        setErrors({ verify: parsed.error.flatten().fieldErrors.code?.[0] });
        return;
      }
    }

    setErrors({});
    signIn(trustedDevice);
    showToast(
      trustedDevice
        ? 'TOTP 核验通过，已将本设备记为 14 天受信任终端'
        : 'TOTP 核验通过，已建立单次会话',
    );
    void navigate({ to: '/' });
  };

  return {
    workspace,
    theme,
    toggleTheme,
    step,
    setStep,
    account,
    setAccount,
    password,
    setPassword,
    totpCode,
    setTotpCode: (next: string) => {
      setTotpCode(next);
      if (errors.verify) setErrors({});
    },
    useRecovery,
    setUseRecovery: (next: boolean) => {
      setUseRecovery(next);
      setErrors({});
    },
    recoveryCode,
    setRecoveryCode,
    trustedDevice,
    setTrustedDevice,
    errors,
    submitStep1,
    submitStep2,
  };
}
