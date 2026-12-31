import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { useDesktopBridge } from '../../../../core/desktop-context';
import { useWorkspace } from '../../../../core/workspace-context';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { SectionHeader, SurfaceCard } from '../../../../shared/components/ui/surface-card';
import { useLocalDaemon } from '../../../../shared/hooks/use-local-daemon';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { LocalConnections } from '../../../infrastructure';
import { HostRoleCard } from './host-role-card';

/** Desktop configuration, network access and local CLI installation. */
export function DesktopClientSettingsPage() {
  const desktop = useDesktopBridge();
  const { workspace } = useWorkspace();
  const showToast = useToastStore((s) => s.show);
  const [busy, setBusy] = useState(false);
  const daemon = useLocalDaemon(desktop);
  const details = useQuery({
    queryKey: [workspace.id, 'desktop', 'client'],
    enabled: !!desktop,
    queryFn: async () =>
      desktop ? Promise.all([desktop.connection.getState(), desktop.system.getCliStatus()]) : null,
    gcTime: 0,
  });
  const [connection, cli] = details.data ?? [];
  const refresh = () => Promise.all([daemon.refetch(), details.refetch()]);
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

  async function handleInstallCli() {
    if (!desktop) return;
    setBusy(true);
    try {
      const next = await desktop.system.installCli();
      await details.refetch();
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
      description="管理当前电脑的主面板连接、本机身份（开发机通道 / 边缘设备）、临时预览、虚拟组网与 solomast CLI。"
      actions={
        <Button size="sm" variant="ghost" disabled={busy} onClick={() => void refresh()}>
          刷新状态
        </Button>
      }
    >
      <HostRoleCard desktop={desktop} daemon={daemon.data} busy={busy} setBusy={setBusy} />
      <LocalConnections key={workspace.id} desktop={desktop} status={daemon.data} busy={busy} />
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
            disabled={busy}
            onClick={() =>
              void desktop.connection.disconnect().then(
                () => window.location.reload(),
                () => showToast('未能切换主面板，请检查设备后台。'),
              )
            }
          >
            切换主面板并停止本机连接
          </Button>
        </div>
      </SurfaceCard>
    </PageShell>
  );
}
