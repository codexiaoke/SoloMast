import type { ExternalAgent } from '@solomast/api-client';
import { useProjectAgentActivity } from '../../../../../core/agents-api';
import { Button } from '../../../../../shared/components/ui/button';
import { Drawer } from '../../../../../shared/components/ui/dialog-shells';
import { AgentReports } from '../components/agent-reports';

interface Props {
  agent: ExternalAgent | null;
  projectId: string;
  onClose: () => void;
  onManageAgents?: () => void;
}

export function AgentDeliveryDrawer({ agent, projectId, onClose, onManageAgents }: Props) {
  const query = useProjectAgentActivity(agent?.workspaceId ?? '', projectId);
  const reports = query.data?.reports.filter((r) => r.agentId === agent?.id) ?? [];
  return (
    <Drawer
      open={!!agent}
      onClose={onClose}
      title={`${agent?.name ?? 'Agent'} · 历史回报`}
      subtitle="本项目最近 50 条回报"
      footer={
        <>
          {onManageAgents && (
            <Button variant="ghost" size="sm" onClick={onManageAgents}>
              查看 Agent 协作
            </Button>
          )}
          <Button variant="secondary" size="sm" onClick={onClose}>
            关闭
          </Button>
        </>
      }
    >
      {agent &&
        (reports.length ? (
          <AgentReports projectId={projectId} agents={[agent]} reports={reports} />
        ) : (
          <p className="text-[13px] text-[var(--sm-text-muted)]">
            {query.isLoading ? '正在读取回报…' : query.isError ? '回报加载失败' : '暂无本项目回报'}
          </p>
        ))}
    </Drawer>
  );
}
