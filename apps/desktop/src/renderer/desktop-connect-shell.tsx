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

/**
 * Thin connection gate rendered only before the single primary SoloMast panel
 * URL is configured. Once connected, renders the shared @solomast/workbench
 * through the main-process controlled loopback proxy.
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
      <div className="flex min-h-screen items-center justify-center bg-[#0f1117] text-sm text-[#a1a7b3]">
        正在初始化 SoloMast 桌面端...
      </div>
    );
  }

  if (state.configured && state.proxyBaseUrl) {
    return (
      <WorkbenchApp
        key={state.panelUrl ?? 'panel'}
        apiBaseUrl={state.proxyBaseUrl}
        desktopBridge={bridge}
        useHashRouting
      />
    );
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-[#0f1117] p-6 text-[#e6e9ef]">
      <div className="w-full max-w-md space-y-5 rounded-xl border border-white/10 bg-[#161922] p-6 shadow-2xl">
        <div className="space-y-1">
          <h1 className="text-lg font-semibold tracking-tight">连接到 SoloMast 主面板</h1>
          <p className="text-xs leading-relaxed text-[#9ca3af]">
            输入你自托管的主面板地址（支持公网 HTTPS、局域网 IP
            及自签证书）。连接成功后，可按需选择是否将本机接入为开发机通道或边缘设备。
          </p>
        </div>

        <form onSubmit={(event) => void handleConnect(event)} className="space-y-3">
          <label className="block space-y-1.5 text-xs">
            <span className="font-medium text-[#d1d5db]">主面板地址</span>
            <input
              type="url"
              required
              value={panelUrl}
              onChange={(event) => setPanelUrl(event.target.value)}
              placeholder="https://panel.example.com 或 http://192.168.1.10:8080"
              className="w-full rounded-lg border border-white/15 bg-[#0d1017] px-3 py-2 font-mono text-xs text-white outline-none focus:border-sky-400"
            />
          </label>

          {error && (
            <p className="rounded-lg border border-red-500/30 bg-red-500/10 px-3 py-2 text-xs text-red-200">
              {error}
            </p>
          )}

          <button
            type="submit"
            disabled={busy}
            className="w-full rounded-lg bg-sky-500 px-3 py-2 text-xs font-medium text-slate-950 transition hover:bg-sky-400 disabled:opacity-50"
          >
            {busy ? '正在探测主面板...' : '连接主面板'}
          </button>
        </form>

        {pendingCert && (
          <div className="space-y-3 rounded-lg border border-amber-400/30 bg-amber-500/10 p-3.5 text-xs">
            <div className="font-medium text-amber-200">检测到自签或未受信任的 HTTPS 证书</div>
            <p className="text-[#d1d5db]">
              请核对下方 SHA-256 指纹确实属于你的自托管服务器。确认信任后仅对该主机记住此指纹。
            </p>
            <div className="space-y-1 rounded bg-black/30 p-2 font-mono text-[11px] text-[#e5e7eb]">
              <div>主机：{pendingCert.host}</div>
              <div>主体：{pendingCert.subject}</div>
              <div className="break-all">SHA-256：{pendingCert.fingerprint256}</div>
            </div>
            <div className="flex gap-2">
              <button
                type="button"
                disabled={busy}
                onClick={() => void handleTrustAndSave()}
                className="flex-1 rounded-md bg-amber-400 px-3 py-1.5 font-medium text-slate-950 hover:bg-amber-300 disabled:opacity-50"
              >
                信任此指纹并连接
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => setPendingCert(null)}
                className="rounded-md border border-white/15 px-3 py-1.5 text-[#d1d5db] hover:bg-white/5"
              >
                取消
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
