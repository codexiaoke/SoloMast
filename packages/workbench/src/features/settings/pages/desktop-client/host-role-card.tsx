import type { DaemonStatus, DesktopBridge, HostRole } from '@solomast/desktop-bridge';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { SectionHeader, SurfaceCard } from '../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../shared/hooks/use-toast';

const HOST_ROLES: readonly { id: HostRole; label: string; desc: string }[] = [
  { id: 'client_only', label: '纯客户端', desc: '仅使用主面板和本机工具，关闭对外发布和组网' },
  { id: 'dev_channel', label: '开发机通道', desc: '支持临时预览和虚拟组网，不接受远程运维' },
  { id: 'edge_node', label: '边缘设备', desc: '接入为主面板边缘节点，可跑服务并由云端中转' },
];

const ROLE_LABELS: Record<HostRole, string> = {
  client_only: '纯客户端',
  dev_channel: '开发机通道',
  edge_node: '边缘设备',
};

export function HostRoleCard({
  desktop,
  daemon,
  busy,
  setBusy,
}: {
  desktop: DesktopBridge;
  daemon: DaemonStatus | null | undefined;
  busy: boolean;
  setBusy: (busy: boolean) => void;
}) {
  const showToast = useToastStore((s) => s.show);
  const activeRole = daemon?.hostRole ?? 'client_only';

  async function run(action: () => Promise<unknown>, failure: string) {
    setBusy(true);
    try {
      await action();
    } catch {
      showToast(failure);
    } finally {
      setBusy(false);
    }
  }
  function handleRoleSwitch(role: HostRole) {
    return run(async () => {
      const next = await desktop.daemon.setHostRole({ role });
      if (next.hostRole !== role || (role !== 'client_only' && !next.connected)) {
        showToast('已保存设置，后台尚未确认新身份。');
        return;
      }
      showToast(`本机身份已切换为「${ROLE_LABELS[role]}」`);
    }, '切换本机身份失败。');
  }

  return (
    <SurfaceCard className="space-y-4">
      <SectionHeader
        title="本机身份模式"
        subtitle="切换到纯客户端会停止本机连接。紧急解绑还会删除设备身份和本机网络授权。"
        action={
          <Badge tone={daemon?.connected ? 'ok' : 'neutral'}>
            {daemon?.connected ? '后台服务在线' : '后台待命'}
          </Badge>
        }
      />
      <div className="grid grid-cols-1 gap-2.5 md:grid-cols-3">
        {HOST_ROLES.map((item) => (
          <button
            key={item.id}
            type="button"
            disabled={busy}
            onClick={() => void handleRoleSwitch(item.id)}
            className={`cursor-pointer rounded-[var(--sm-radius-md)] border p-3 text-left transition ${
              activeRole === item.id
                ? 'border-[var(--sm-accent)] bg-[var(--sm-bg-well)]'
                : 'border-[var(--sm-hairline)] hover:border-[var(--sm-border-hover)]'
            }`}
          >
            <div className="text-[13px] font-medium text-[var(--sm-text)]">{item.label}</div>
            <div className="mt-1 text-[11.5px] leading-relaxed text-[var(--sm-text-muted)]">
              {item.desc}
            </div>
          </button>
        ))}
      </div>
      {activeRole !== 'client_only' ? (
        <div className="flex flex-wrap items-center gap-2 border-t border-[var(--sm-hairline)] pt-3">
          <Button
            size="sm"
            variant="secondary"
            disabled={busy}
            onClick={() =>
              void run(
                () => desktop.daemon.setRemotePaused({ paused: !daemon?.remotePaused }),
                '未能更新远程管理状态。',
              )
            }
          >
            {daemon?.remotePaused ? '恢复远程管理' : '暂停远程管理'}
          </Button>
          <Button
            size="sm"
            variant="ghost"
            disabled={busy}
            onClick={() =>
              void run(async () => {
                await desktop.daemon.emergencyUnbind();
                showToast('已完成本地紧急解绑，所有活跃通道已断开。');
              }, '未能确认紧急解绑。请检查本机后台和网络授权。')
            }
          >
            紧急解绑本机
          </Button>
        </div>
      ) : null}
    </SurfaceCard>
  );
}
