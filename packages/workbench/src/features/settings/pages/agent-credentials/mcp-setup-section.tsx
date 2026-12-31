import type { ExternalAgent } from '@solomast/api-client';
import { useState } from 'react';
import { useApiBaseUrl } from '../../../../core/api-context';
import { Button } from '../../../../shared/components/ui/button';
import { SegmentedControl, SurfaceCard } from '../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../shared/hooks/use-toast';

import { DesktopAgentAutoSetup } from './desktop-agent-auto-setup';
import { McpConnectionTest } from './mcp-connection-test';

const templates = [
  { id: 'codex', label: 'Codex' },
  { id: 'claude_code', label: 'Claude Code' },
  { id: 'cursor', label: 'Cursor' },
  { id: 'custom', label: 'curl' },
] as const;

function template(client: ExternalAgent['clientType'], endpoint: string) {
  switch (client) {
    case 'codex':
      return (
        '[mcp_servers.solomast]\nurl = ' +
        JSON.stringify(endpoint) +
        '\nbearer_token_env_var = "SOLOMAST_AGENT_TOKEN"'
      );
    case 'claude_code':
      return (
        'claude mcp add --transport http solomast "' +
        endpoint +
        '" --header "Authorization: Bearer $SOLOMAST_AGENT_TOKEN"'
      );
    case 'cursor':
      return JSON.stringify(
        {
          mcpServers: {
            solomast: {
              url: endpoint,
              headers: { Authorization: `Bearer \${env:SOLOMAST_AGENT_TOKEN}` },
            },
          },
        },
        null,
        2,
      );
    case 'custom':
      return (
        'curl -sS "' +
        endpoint +
        '" -H "Authorization: Bearer $SOLOMAST_AGENT_TOKEN" -H "Content-Type: application/json" -d \'{"jsonrpc":"2.0","id":1,"method":"tools/list"}\''
      );
  }
}

// Rotation may start far down the credential list.
function revealToken(node: HTMLDivElement | null) {
  node?.scrollIntoView({ block: 'nearest' });
}

interface Props {
  projectId?: string;
  projects: readonly { id: string; name: string }[];
  issued: { agent: ExternalAgent; token: string } | null;
  onDismiss: () => void;
}

export function McpSetupSection({ projectId, projects, issued, onDismiss }: Props) {
  const base = useApiBaseUrl() || window.location.origin;
  const endpoint = new URL('/mcp', base).href;
  const [client, setClient] = useState<ExternalAgent['clientType']>(
    issued?.agent.clientType ?? 'codex',
  );
  const [showToken, setShowToken] = useState(false);
  const show = useToastStore((s) => s.show);
  const code = template(client, endpoint);
  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      show('已复制');
    } catch {
      show('请手动复制');
    }
  }
  return (
    <SurfaceCard className="space-y-3 text-[13px]">
      {issued && (
        <div ref={revealToken} className="space-y-2 border-b border-[var(--sm-hairline)] pb-3">
          <p className="font-medium">{issued.agent.name} · 令牌仅展示一次，离开后无法找回</p>
          <div className="flex flex-wrap items-center gap-2">
            <input
              aria-label="新签发的令牌"
              type={showToken ? 'text' : 'password'}
              readOnly
              value={issued.token}
              className="sm-mono min-w-0 basis-full sm:flex-1 rounded-md border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2 py-1.5"
            />
            <Button size="sm" variant="ghost" onClick={() => setShowToken(!showToken)}>
              {showToken ? '隐藏' : '显示'}
            </Button>
            <Button size="sm" onClick={() => void copy(issued.token)}>
              复制令牌
            </Button>
            <Button size="sm" variant="secondary" onClick={onDismiss}>
              已保存，关闭
            </Button>
          </div>
        </div>
      )}
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-medium">MCP 地址</span>
        <code className="break-all text-xs">{endpoint}</code>
        <Button size="sm" variant="ghost" onClick={() => void copy(endpoint)}>
          复制地址
        </Button>
      </div>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <SegmentedControl
          ariaLabel="客户端配置"
          options={templates}
          value={client}
          onChange={setClient}
        />
        <Button size="sm" variant="secondary" onClick={() => void copy(code)}>
          复制配置
        </Button>
      </div>
      <pre className="sm-mono overflow-auto rounded-md bg-[var(--sm-bg-well)] p-3 text-xs leading-relaxed">
        {code}
      </pre>
      <p className="text-xs leading-relaxed text-[var(--sm-text-muted)]">
        在运行客户端的电脑上设置环境变量 SOLOMAST_AGENT_TOKEN，值为签发的令牌。
        {client === 'codex'
          ? '将配置加入 ~/.codex/config.toml。'
          : client === 'cursor'
            ? '将配置加入用户级 mcp.json。'
            : client === 'claude_code'
              ? '在项目目录运行命令。'
              : '运行命令查看可用工具。'}
      </p>
      <DesktopAgentAutoSetup endpoint={endpoint} issued={issued} />
      <McpConnectionTest
        endpoint={endpoint}
        projects={projects}
        projectId={projectId}
        issued={issued}
      />
    </SurfaceCard>
  );
}
