import type {
  DesktopBridge,
  PanelConnectionState,
  TofuCertificateInfo,
} from '@solomast/desktop-bridge';
import { WorkbenchApp } from '@solomast/workbench';
import { type FormEvent, useEffect, useState } from 'react';

interface Props {
  bridge: DesktopBridge;
}

function syncSavedThemeAttribute(): void {
  try {
    const saved = window.localStorage.getItem('solomast.theme');
    if (saved === 'dark' || saved === 'light') {
      document.documentElement.dataset.theme = saved;
    }
  } catch {
    // Keep default theme attribute when storage is unavailable.
  }
}

/**
 * Thin connection gate rendered only before the single primary SoloMast panel
 * URL is configured. Uses the exact same semantic CSS tokens as @solomast/workbench
 * so startup, connection, login, and console never flash between dark and light themes.
 */
export function DesktopConnectShell({ bridge }: Props) {
  const [state, setState] = useState<PanelConnectionState | null>(null);
  const [panelUrl, setPanelUrl] = useState(
    import.meta.env.VITE_SOLOMAST_PANEL_URL ?? 'http://127.0.0.1:8080',
  );
  const [pendingCert, setPendingCert] = useState<TofuCertificateInfo | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    syncSavedThemeAttribute();
    void bridge.connection.getState().then((initial) => {
      setState(initial);
      if (initial.panelUrl) {
        setPanelUrl(initial.panelUrl);
      }
    });
  }, [bridge]);

  async function handleConnect(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError(null);
    setPendingCert(null);
    try {
      const probe = await bridge.connection.probe({ panelUrl });
      if (probe.status === 'untrusted_certificate' && probe.certificate) {
        setPendingCert(probe.certificate);
        return;
      }
      if (probe.status !== 'ok') {
        setError(probe.message);
        return;
      }
      const saved = await bridge.connection.save({ panelUrl: probe.normalizedUrl });
      setState(saved);
    } catch (err) {
      setError(err instanceof Error ? err.message : '连接主面板失败，请检查地址与网络。');
    } finally {
      setBusy(false);
    }
  }

  async function handleTrustAndSave() {
    if (!pendingCert) {
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const saved = await bridge.connection.save({
        panelUrl,
        trustedFingerprint256: pendingCert.fingerprint256,
      });
      setPendingCert(null);
      setState(saved);
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存信任证书失败。');
    } finally {
      setBusy(false);
    }
  }

  if (!state) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[var(--sm-bg-shell)] text-sm text-[var(--sm-text-muted)]">
        正在初始化 SoloMast 桌面端...
      </div>
    );
  }

  if (state.configured && state.proxyBaseUrl) {
    return (
      <div className="flex h-dvh flex-col overflow-hidden bg-[var(--sm-bg-shell)]">
        <div
          aria-hidden="true"
          className="sm-desktop-drag flex h-9 shrink-0 items-center justify-center bg-[var(--sm-bg-shell)] text-[11.5px] font-medium text-[var(--sm-text-muted)]"
        >
          SoloMast
        </div>
        <div className="min-h-0 flex-1 overflow-hidden">
          <WorkbenchApp
            key={state.panelUrl ?? 'panel'}
            apiBaseUrl={state.proxyBaseUrl}
            desktopBridge={bridge}
            useHashRouting
          />
        </div>
      </div>
    );
  }

  return (
    <div className="flex h-dvh flex-col overflow-hidden bg-[var(--sm-bg-shell)] text-[var(--sm-text)]">
      <div
        aria-hidden="true"
        className="sm-desktop-drag flex h-9 shrink-0 items-center justify-center text-[11.5px] font-medium text-[var(--sm-text-muted)]"
      >
        SoloMast
      </div>
      <div className="flex min-h-0 flex-1 items-center justify-center p-6">
        <div className="w-full max-w-md space-y-5 rounded-xl border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-stage)] p-6 shadow-lg">
          <div className="space-y-1">
            <h1 className="text-lg font-semibold tracking-tight text-[var(--sm-text)]">
              连接到 SoloMast 主面板
            </h1>
            <p className="text-xs leading-relaxed text-[var(--sm-text-muted)]">
              输入你自托管的主面板地址（支持公网 HTTPS、局域网 IP
              及自签证书）。连接成功后，可按需选择是否将本机接入为开发机通道或边缘设备。
            </p>
          </div>

          <form onSubmit={(event) => void handleConnect(event)} className="space-y-3">
            <label className="block space-y-1.5 text-xs">
              <span className="font-medium text-[var(--sm-text)]">主面板地址</span>
              <input
                type="url"
                required
                value={panelUrl}
                onChange={(event) => setPanelUrl(event.target.value)}
                placeholder="https://panel.example.com 或 http://192.168.1.10:8080"
                className="sm-mono w-full rounded-lg border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-xs text-[var(--sm-text)] outline-none focus:border-[var(--sm-accent)]"
              />
            </label>

            {error && (
              <p className="rounded-lg border border-[var(--sm-tint-coral-border)] bg-[var(--sm-tint-coral-bg)] px-3 py-2 text-xs text-[var(--sm-tint-coral-fg)]">
                {error}
              </p>
            )}

            <button
              type="submit"
              disabled={busy}
              className="w-full cursor-pointer rounded-lg bg-[var(--sm-text)] px-3 py-2 text-xs font-medium text-[var(--sm-bg-stage)] transition hover:opacity-90 disabled:opacity-50"
            >
              {busy ? '正在探测主面板...' : '连接主面板'}
            </button>
          </form>

          {pendingCert && (
            <div className="space-y-3 rounded-lg border border-[var(--sm-tint-amber-border)] bg-[var(--sm-tint-amber-bg)] p-3.5 text-xs">
              <div className="font-medium text-[var(--sm-tint-amber-fg)]">
                检测到自签或未受信任的 HTTPS 证书
              </div>
              <p className="text-[var(--sm-text-muted)]">
                请核对下方 SHA-256 指纹确实属于你的自托管服务器。确认信任后仅对该主机记住此指纹。
              </p>
              <div className="sm-mono space-y-1 rounded bg-[var(--sm-bg-well)] p-2 text-[11px] text-[var(--sm-text)]">
                <div>主机：{pendingCert.host}</div>
                <div>主体：{pendingCert.subject}</div>
                <div className="break-all">SHA-256：{pendingCert.fingerprint256}</div>
              </div>
              <div className="flex gap-2">
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => void handleTrustAndSave()}
                  className="flex-1 cursor-pointer rounded-md bg-[var(--sm-tint-amber-fg)] px-3 py-1.5 font-medium text-[var(--sm-bg-stage)] hover:opacity-90 disabled:opacity-50"
                >
                  信任此指纹并连接
                </button>
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => setPendingCert(null)}
                  className="cursor-pointer rounded-md border border-[var(--sm-hairline-strong)] px-3 py-1.5 text-[var(--sm-text)] hover:bg-[var(--sm-bg-well)]"
                >
                  取消
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
