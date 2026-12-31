import type { ManagedRelay, VirtualNetwork } from '@solomast/api-client';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { muted } from '../apps/store';
import type { Edit } from './network-dialog';
import { RelayLimits } from './relay-budget';

function status(r: ManagedRelay) {
  switch (r.state) {
    case 'stopped':
      return '已停用';
    case 'listening':
      return '正在监听';
    case 'pending':
      return r.enabled ? '等待启动回执' : '等待停止回执';
    case 'offline':
      return r.enabled ? '未收到心跳' : '停止未确认';
    case 'mismatch':
      return '配置已变更';
    case 'exhausted':
      return '额度不足，已停转';
    case 'unconfigured':
      return '等待配置限额';
    case 'failed':
      return '监听失败，正在重试';
  }
}

export function RelayList({
  network,
  networks,
  edit,
}: {
  network: VirtualNetwork;
  networks: VirtualNetwork[];
  edit: (change: Edit) => void;
}) {
  const relays = network.relays ?? [];
  return (
    <div className="space-y-2 border-t border-[var(--sm-hairline)] pt-3 text-xs">
      <h3 className="font-medium">受管中继</h3>
      <p className={muted}>
        {relays.length
          ? '优先直连，直连中断时由 EasyTier 自动选路。监听回执仅表示端口已启动，实际路径请在连接设备上查看。'
          : '尚未配置专属中继。可由部署管理员为此网络添加节点。'}
      </p>
      {relays.map((r) => {
        const waiting = !r.enabled && r.state !== 'stopped';
        return (
          <div key={r.id} className="flex flex-wrap items-center justify-between gap-2">
            <div className="min-w-0 space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <strong>{r.node ? `节点 ${r.node} · ${r.id}` : r.id}</strong>
                <Badge
                  tone={
                    r.state === 'listening' ? 'accent' : r.state === 'stopped' ? 'neutral' : 'warn'
                  }
                >
                  {status(r)}
                </Badge>
                {r.peer && <code className="sm-mono break-all">{r.peer}</code>}
              </div>
              {r.budget ? (
                <RelayLimits network={network} networks={networks} relay={r} budget={r.budget} />
              ) : (
                <p className={muted}>此部署不支持共享限额。</p>
              )}
              {r.sampledAt && (
                <p className={muted}>上次回执 {new Date(r.sampledAt).toLocaleString()}</p>
              )}
              {(r.state === 'offline' || r.state === 'failed' || r.state === 'mismatch') && (
                <p className={muted}>请检查节点服务、端口和部署配置，恢复后刷新核对。</p>
              )}
            </div>
            {r.deviceId && (
              <Button
                size="sm"
                variant="secondary"
                aria-label={`安装节点服务 ${r.node}`}
                onClick={() => edit({ network, relay: r, action: 'installRelay' })}
              >
                安装服务
              </Button>
            )}
            <Button
              size="sm"
              variant="secondary"
              disabled={waiting || (!r.enabled && r.budget?.version === 0)}
              aria-label={`${r.enabled ? '停用' : r.node ? '部署' : '启用'}中继 ${r.id}`}
              onClick={() =>
                edit({ network, relay: r, action: r.enabled ? 'disableRelay' : 'enableRelay' })
              }
            >
              {waiting ? '待确认' : r.enabled ? '停用' : r.node ? '部署' : '启用'}
            </Button>
          </div>
        );
      })}
    </div>
  );
}

export function RelayImpact({ relay, network }: { relay: ManagedRelay; network: VirtualNetwork }) {
  const backup = network.relays.some(
    (r) => r.id !== relay.id && r.enabled && r.state === 'listening',
  );
  return (
    <div className="space-y-2 text-sm">
      {relay.node && (
        <p>
          节点 {relay.node} 将{relay.enabled ? '停止' : '部署'}此网络的中继，其他网络保持运行。
        </p>
      )}
      <p className="break-all">
        {network.name} · {relay.id} {relay.peer}
      </p>
      {relay.enabled ? (
        <p>
          停止该节点会中断经它转发的流量。
          {backup
            ? '还有其他监听节点，已获授权的设备会尝试切换。'
            : '目前没有其他已确认监听的中继，无法直连的设备可能失去访问。'}
          直连可继续使用。
        </p>
      ) : (
        <p>
          将在受信服务器上启动独立核心并监听预设端口，消耗节点带宽。确认监听后才会将它加入新设备的候选列表。已有设备如未领取过此节点，需重新申请。
        </p>
      )}
    </div>
  );
}
