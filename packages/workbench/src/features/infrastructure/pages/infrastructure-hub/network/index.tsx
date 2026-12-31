import type { NetworkRequestCode } from '@solomast/desktop-bridge';
import { useNavigate } from '@tanstack/react-router';
import { useEffect, useState } from 'react';
import { useDesktopBridge } from '../../../../../core/desktop-context';
import { PageShell } from '../../../../../shared/components/layout/page-shell';
import { Button } from '../../../../../shared/components/ui/button';
import { useLocalDaemon } from '../../../../../shared/hooks/use-local-daemon';
import { LocalConnections } from '../../../components/local-connections';
import { JoinNetwork } from './join-network';
import { WorkspaceNetworks } from './workspace-networks';

export function NetworkView() {
  const desktop = useDesktopBridge();
  const status = useLocalDaemon(desktop);
  const navigate = useNavigate();
  const [request, setRequest] = useState<NetworkRequestCode>();
  const [ticket, setTicket] = useState('');
  const enabled =
    !status.isError && status.data?.connected && status.data.hostRole !== 'client_only';
  useEffect(() => {
    // The daemon drops its single-use proof on role loss and after ten minutes.
    if (!enabled) {
      setRequest(undefined);
      setTicket('');
      return;
    }
    if (!request) return;
    const timer = window.setTimeout(() => {
      setRequest(undefined);
      setTicket('');
    }, Date.parse(request.expiresAt) - Date.now());
    return () => window.clearTimeout(timer);
  }, [enabled, request]);
  return (
    <PageShell
      title="内网穿透与虚拟组网"
      description={
        desktop
          ? '管理员在工作空间批准设备申请。本机连接独立运行，切换工作空间不会断开。'
          : '在网页管理网络和授权。请在桌面端或命令行申请加入、连接服务和发布临时预览。'
      }
      actions={
        desktop && (
          <Button
            size="sm"
            variant="secondary"
            onClick={() => void navigate({ to: '/settings', search: { tab: 'desktop' } })}
          >
            客户端设置
          </Button>
        )
      }
    >
      <WorkspaceNetworks requestCode={enabled ? request?.code : undefined} approved={setTicket} />
      {desktop && (
        <LocalConnections
          desktop={desktop}
          status={status.isError ? undefined : status.data}
          enrollment={(profiles) => (
            <JoinNetwork
              desktop={desktop}
              profiles={profiles}
              request={request}
              setRequest={setRequest}
              ticket={ticket}
              setTicket={setTicket}
            />
          )}
        />
      )}
    </PageShell>
  );
}
