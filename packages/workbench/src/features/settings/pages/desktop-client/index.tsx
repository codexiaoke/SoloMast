import type {
  CliStatus,
  DaemonStatus,
  HostRole,
  PanelConnectionState,
} from '@solomast/desktop-bridge';
import { useCallback, useEffect, useState } from 'react';

import { useDesktopBridge } from '../../../../core/desktop-context';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { SectionHeader, SurfaceCard } from '../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../shared/hooks/use-toast';

const HOST_ROLES: readonly { id: HostRole; label: string; desc: string }[] = [
  { id: 'client_only', label: '纯客户端', desc: '仅操作主面板与本机工具，不启后台节点服务' },
  { id: 'dev_channel', label: '开发机通道', desc: '支持共享开发库隧道与本机临时预览，拒远程运维' },
  { id: 'edge_node', label: '边缘设备', desc: '接入为主面板边缘节点，可跑服务并由云端中转' },
];

const ROLE_LABELS: Record<HostRole, string> = {
  client_only: '纯客户端',
  dev_channel: '开发机通道',
  edge_node: '边缘设备',
};

/**
 * Settings page exclusively for SoloMast Desktop: manages primary panel binding,
 * three-tier local host identity, time-limited local previews, solomast CLI PATH,
 * emergency offline controls, and redacted diagnostics export.
 */
export function DesktopClientSettingsPage() {
  const desktop = useDesktopBridge();
  const showToast = useToastStore((s) => s.show);
  const [connection, setConnection] = useState<PanelConnectionState | null>(null);
  const [daemon, setDaemon] = useState<DaemonStatus | null>(null);
  const [cli, setCli] = useState<CliStatus | null>(null);
  const [previewPort, setPreviewPort] = useState('5173');
  const [busy, setBusy] = useState(false);

  const refresh = useCallback(async () => {
    if (!desktop) return;
    try {
      const [connState, daemonState, cliState] = await Promise.all([
        desktop.connection.getState(),
        desktop.daemon.getStatus(),
        desktop.system.getCliStatus(),
      ]);
      setConnection(connState);
      setDaemon(daemonState);
      setCli(cliState);
    } catch {
      // Keep settings page interactive if local IPC probing fails.
    }
  }, [desktop]);

  useEffect(() => {
    if (!desktop) return;
    void refresh();
    return desktop.events.onDaemonStatusChanged((next) => setDaemon(next));
  }, [desktop, refresh]);

  if (!desktop) {
    return (
      <PageShell
        title="客户端设置"
        description="本机身份、命令行与本地通道管理仅在 SoloMast 桌面端中可用。"
      >
        <SurfaceCard className="text-[13px] text-[var(--sm-text-muted)]">
          当前正在标准浏览器中访问工作台，无需配置桌面端本机服务。
        </SurfaceCard>
      </PageShell>
    );
  }

  const activeRole = daemon?.hostRole ?? 'client_only';

  async function handleRoleSwitch(role: HostRole) {
    if (!desktop) return;
    setBusy(true);
    try {
      const next = await desktop.daemon.setHostRole({ role });
      setDaemon(next);
      showToast(`本机身份已切换为「${ROLE_LABELS[role]}」`);
    } catch (err) {
      showToast(err instanceof Error ? err.message : '切换本机身份失败');
    } finally {
      setBusy(false);
    }
  }

  async function handleCreatePreview() {
    if (!desktop) return;
    const port = Number.parseInt(previewPort, 10);
    if (!Number.isInteger(port) || port < 1 || port > 65535) {
      showToast('请输入有效端口号（1-65535）');
      return;
    }
    setBusy(true);
    try {
      const share = await desktop.daemon.createLocalPreview({ port, ttlMinutes: 120 });
      showToast(`已开启本地预览：${share.localTarget}`);
      await refresh();
    } catch (err) {
      showToast(err instanceof Error ? err.message : '开启本地预览失败');
    } finally {
      setBusy(false);
    }
  }

  async function handleInstallCli() {
    if (!desktop) return;
    setBusy(true);
    try {
      const next = await desktop.system.installCli();
      setCli(next);
      showToast(next.installPath ? `已安装 solomast CLI 到 ${next.installPath}` : 'CLI 安装完成');
    } catch (err) {
      showToast(err instanceof Error ? err.message : '安装 solomast CLI 失败');
    } finally {
      setBusy(false);
    }
  }

  return (
    <PageShell
      title="客户端"
      description="管理当前电脑的主面板连接、本机身份（开发机通道 / 边缘设备）、临时预览与 solomast CLI。"
      actions={
        <Button size="sm" variant="ghost" disabled={busy} onClick={() => void refresh()}>
          刷新状态
        </Button>
      }
    >
      <SurfaceCard className="space-y-4">
        <SectionHeader
          title="本机身份模式"
          subtitle="决定这台电脑是否运行独立 Go 后台服务（solomast-device），退出桌面窗口不会中断已有连接"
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
                void desktop.daemon
                  .setRemotePaused({ paused: !(daemon?.remotePaused ?? false) })
                  .then(setDaemon)
              }
            >
              {daemon?.remotePaused ? '恢复远程管理' : '暂停远程管理'}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              disabled={busy}
              onClick={() =>
                void desktop.daemon.emergencyUnbind().then((next) => {
                  setDaemon(next);
                  showToast('已完成本地紧急解绑，所有活跃通道已断开');
                })
              }
            >
              紧急解绑本机
            </Button>
          </div>
        ) : null}
      </SurfaceCard>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <SurfaceCard className="space-y-3">
          <SectionHeader
            title="本机端口临时预览"
            subtitle="将本机开发端口暴露为默认 2 小时自动过期的临时链接，也可由 Agent 通过 MCP 触发"
          />
          <div className="flex items-center gap-2">
            <input
              type="number"
              min={1}
              max={65535}
              value={previewPort}
              onChange={(event) => setPreviewPort(event.target.value)}
              className="sm-mono h-8 w-28 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 text-xs"
            />
            <Button
              size="sm"
              variant="primary"
              disabled={busy}
              onClick={() => void handleCreatePreview()}
            >
              开启临时预览
            </Button>
          </div>
          {(daemon?.shares ?? []).length > 0 ? (
            <div className="space-y-1.5">
              {(daemon?.shares ?? []).map((share) => (
                <div
                  key={share.id}
                  className="flex items-center justify-between gap-2 rounded-[var(--sm-radius-md)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12px]"
                >
                  <div className="min-w-0">
                    <div className="truncate font-medium">{share.label}</div>
                    <div className="sm-mono truncate text-[11px] text-[var(--sm-text-muted)]">
                      {share.publicUrl ?? share.localTarget}
                    </div>
                  </div>
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() =>
                      void desktop.daemon
                        .stopLocalShare({ shareId: share.id })
                        .then(() => refresh())
                    }
                  >
                    停止
                  </Button>
                </div>
              ))}
            </div>
          ) : (
            <p className="text-[12px] text-[var(--sm-text-muted)]">
              当前没有运行中的本机隧道或临时预览。
            </p>
          )}
        </SurfaceCard>

        <SurfaceCard className="space-y-3">
          <SectionHeader
            title="主面板连接与 solomast CLI"
            subtitle="桌面端与终端命令行共用同一主面板配置与本地项目目录绑定"
            action={
              <Badge tone={cli?.installedInPath ? 'ok' : 'neutral'}>
                {cli?.installedInPath ? 'CLI 已就绪' : 'CLI 未注册 PATH'}
              </Badge>
            }
          />
          <div className="space-y-1 text-[12px]">
            <div className="text-[var(--sm-text-muted)]">当前主面板</div>
            <div className="sm-mono truncate text-[var(--sm-text)]">
              {connection?.panelUrl ?? '未配置'}
            </div>
          </div>
          <div className="space-y-1 text-[12px]">
            <div className="text-[var(--sm-text-muted)]">CLI 路径</div>
            <div className="sm-mono truncate text-[11.5px] text-[var(--sm-text)]">
              {cli?.installPath ?? cli?.bundledPath ?? '未检测到内置 CLI 二进制'}
            </div>
          </div>
          <div className="flex flex-wrap gap-2 pt-1">
            <Button
              size="sm"
              variant="secondary"
              disabled={busy || !cli?.bundledAvailable}
              onClick={() => void handleInstallCli()}
            >
              安装 solomast 到命令行
            </Button>
            <Button
              size="sm"
              variant="ghost"
              disabled={busy}
              onClick={() =>
                void desktop.system.exportDiagnostics().then((res) => {
                  if (!res.canceled && res.filePath) showToast(`已导出诊断包：${res.filePath}`);
                })
              }
            >
              导出诊断包
            </Button>
            <Button
              size="sm"
              variant="ghost"
              onClick={() =>
                void desktop.connection.disconnect().then(() => {
                  window.location.reload();
                })
              }
            >
              切换主面板
            </Button>
          </div>
        </SurfaceCard>
      </div>
    </PageShell>
  );
}
