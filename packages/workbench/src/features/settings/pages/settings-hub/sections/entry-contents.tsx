import type { VaultItem } from '@solomast/api-client';
import type { DesktopBridge } from '@solomast/desktop-bridge';
import { useEffect, useState } from 'react';
import { useDesktopBridge } from '../../../../../core/desktop-context';
import { Button } from '../../../../../shared/components/ui/button';
import { fieldLabels } from '../catalog';
import { muted } from '../controls';
import type { Vault } from '../use-vault';

async function fingerprint(value: string) {
  const hash = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(value));
  return new Uint8Array(hash).join(',');
}

// Only clear the original value, without requesting permission to read other clipboard data.
async function clearIfUnchanged(expected: string) {
  try {
    if (!document.hasFocus()) return;
    const permission = await navigator.permissions.query({
      name: 'clipboard-read' as PermissionName,
    });
    if (
      permission.state === 'granted' &&
      (await fingerprint(await navigator.clipboard.readText())) === expected
    ) {
      await navigator.clipboard.writeText('');
    }
  } catch {
    // Background tabs and some browsers cannot read the clipboard.
  }
}
async function copy(value: string, toast: Vault['toast'], desktop: DesktopBridge | null) {
  if (desktop) {
    try {
      await desktop.system.copySecret({ value, clearAfterMs: 30000 });
      toast('已复制。桌面端将在 30 秒后可靠清空剪贴板（切窗口也生效）。');
      return;
    } catch {
      // Fall back to standard browser clipboard API.
    }
  }
  try {
    await navigator.clipboard.writeText(value);
  } catch {
    toast('无法访问剪贴板，请手动复制。');
    return;
  }
  try {
    const permission = await navigator.permissions.query({
      name: 'clipboard-read' as PermissionName,
    });
    if (permission.state === 'granted') {
      const expected = await fingerprint(value);
      window.setTimeout(() => void clearIfUnchanged(expected), 30000);
      toast('已复制。页面在前台时，30 秒后尝试清除。');
      return;
    }
  } catch {
    // A write-only clipboard is still useful for quick copy.
  }
  toast('已复制，请用完后手动清理剪贴板。');
}

export function EntryContents({ item, vault }: { item: VaultItem; vault: Vault }) {
  const desktop = useDesktopBridge();
  const [fields, setFields] = useState<Record<string, string>>();
  // Plaintext stays in this keyed detail pane and disappears on backgrounding or timeout.
  useEffect(() => {
    if (!fields) return;
    const hide = () => setFields(undefined);
    const timer = setTimeout(hide, 30000);
    document.addEventListener('visibilitychange', hide);
    window.addEventListener('pagehide', hide);
    return () => {
      clearTimeout(timer);
      document.removeEventListener('visibilitychange', hide);
      window.removeEventListener('pagehide', hide);
    };
  }, [fields]);
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-[var(--sm-bg-well)] p-3">
        {!fields && item.kind === 'login' ? (
          <div className="flex flex-wrap">
            {(['username', 'password'] as const).map((key) => (
              <Button
                key={key}
                size="sm"
                variant="ghost"
                disabled={vault.busy}
                onClick={() => {
                  void vault
                    .reveal(item, (f) => {
                      if (!document.hidden && f[key]) void copy(f[key], vault.toast, desktop);
                    })
                    .catch(vault.report);
                }}
              >
                复制{fieldLabels[key]}
              </Button>
            ))}
          </div>
        ) : (
          <span className={muted}>{fields ? '30 秒后隐藏' : '••••••••••••'}</span>
        )}
        <Button
          variant="secondary"
          size="sm"
          disabled={vault.busy}
          onClick={() =>
            fields
              ? setFields(undefined)
              : void vault
                  .reveal(item, (f) => {
                    if (!document.hidden) setFields(f);
                  })
                  .catch(vault.report)
          }
        >
          {fields ? '隐藏内容' : '查看内容'}
        </Button>
      </div>
      {fields &&
        Object.entries(fields)
          .filter(([, v]) => v)
          .map(([key, value]) => (
            <div key={key}>
              <div className="mb-1 flex items-center justify-between">
                <span className={muted}>
                  {Object.hasOwn(fieldLabels, key) ? fieldLabels[key] : key}
                </span>
                <div className="flex">
                  {key === 'url' && /^https?:\/\//i.test(value) && (
                    <a
                      href={value}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="px-2 py-1 text-xs underline"
                    >
                      打开网站
                    </a>
                  )}
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => void copy(value, vault.toast, desktop)}
                  >
                    复制
                  </Button>
                </div>
              </div>
              <div className="max-h-40 select-text overflow-auto whitespace-pre-wrap break-all rounded-md bg-[var(--sm-bg-well)] p-2.5 font-mono">
                {value}
              </div>
            </div>
          ))}
    </div>
  );
}
