import {
  DESKTOP_CHANNELS,
  EmptyInputSchema,
  type PanelConnectionState,
  ProbePanelInputSchema,
  SavePanelConnectionInputSchema,
} from '@solomast/desktop-bridge';

import type { SharedConfigStore } from '../../core/config-store';
import type { LocalDaemonService } from '../../modules/daemon/service';
import { normalizePanelUrl, probePanelEndpoint } from '../../network/panel-probe';
import type { PanelLocalProxy } from '../../network/panel-proxy';
import { normalizeFingerprint } from '../../network/tofu-tls';
import { registerVerifiedIpc } from '../registry';

export interface ConnectionHandlerDeps {
  configStore: SharedConfigStore;
  panelProxy: PanelLocalProxy;
  daemon: LocalDaemonService;
}

/** Registers single-panel connection, health probing, and TOFU certificate trust handlers. */
export function registerConnectionHandlers({
  configStore,
  panelProxy,
  daemon,
}: ConnectionHandlerDeps): void {
  const buildState = async (panelVersion: string | null = null): Promise<PanelConnectionState> => {
    const stored = await configStore.readConnection();
    const host = stored.panelUrl ? new URL(stored.panelUrl).host : null;
    return {
      configured: Boolean(stored.panelUrl),
      panelUrl: stored.panelUrl,
      proxyBaseUrl: stored.panelUrl ? panelProxy.getBaseUrl() : null,
      trustedFingerprint256: host ? (stored.trustedFingerprints[host] ?? null) : null,
      panelVersion,
      lastConnectedAt: stored.lastConnectedAt,
    };
  };

  registerVerifiedIpc(DESKTOP_CHANNELS.getConnectionState, EmptyInputSchema, async () =>
    buildState(),
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.probePanel, ProbePanelInputSchema, async (input) => {
    const stored = await configStore.readConnection();
    const normalized = normalizePanelUrl(input.panelUrl);
    const host = new URL(normalized).host;
    const trusted = input.trustedFingerprint256 ?? stored.trustedFingerprints[host];
    return probePanelEndpoint(normalized, trusted);
  });

  registerVerifiedIpc(
    DESKTOP_CHANNELS.savePanelConnection,
    SavePanelConnectionInputSchema,
    async (input) => {
      const normalized = normalizePanelUrl(input.panelUrl);
      const host = new URL(normalized).host;
      const stored = await configStore.readConnection();
      const fingerprint = input.trustedFingerprint256
        ? normalizeFingerprint(input.trustedFingerprint256)
        : stored.trustedFingerprints[host];

      const probe = await probePanelEndpoint(normalized, fingerprint);
      if (probe.status !== 'ok') {
        throw new Error(probe.message);
      }

      const nextFingerprints = { ...stored.trustedFingerprints };
      if (fingerprint) {
        nextFingerprints[host] = fingerprint;
      }

      if (stored.panelUrl !== normalized) await daemon.changePanel(normalized);
      await configStore.writeConnection({
        ...stored,
        panelUrl: normalized,
        trustedFingerprints: nextFingerprints,
        lastConnectedAt: new Date().toISOString(),
      });

      await panelProxy.setUpstream({
        panelUrl: normalized,
        trustedFingerprint256: fingerprint,
      });

      return buildState(probe.panelVersion);
    },
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.disconnectPanel, EmptyInputSchema, async () => {
    await daemon.changePanel('');
    await panelProxy.clearSessionCookies();
    await configStore.updateConnection((current) => ({
      ...current,
      panelUrl: null,
      lastConnectedAt: null,
    }));
    await panelProxy.setUpstream(null);
    return buildState(null);
  });
}
