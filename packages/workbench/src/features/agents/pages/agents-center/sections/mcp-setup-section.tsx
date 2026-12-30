import type { ExternalAgent } from '@solomast/api-client';
import { useEffect, useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SegmentedControl, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import type { IssuedTokenBanner } from './agent-work-section';

type ClientTemplateId = 'claude_code' | 'cursor' | 'codex' | 'curl';

interface ProbeOutcome {
  ok: boolean;
  summary: string;
  tools: string[];
}

export interface McpSetupSectionProps {
  agents: readonly ExternalAgent[];
  issuedToken: IssuedTokenBanner | null;
  onCopy: (label: string, text: string) => void;
  onOpenCreateAgent: () => void;
}

const CAPABILITIES = [
  {
    group: '只读能力',
    items: ['查询已授权项目列表', '读取项目记忆与任务上下文', '检索想法池内容'],
  },
  {
    group: '开发协作（需开发/运维权限）',
    items: ['推送开发进度与交接笔记', '在授权项目下新建任务', '更新项目任务状态'],
  },
] as const;

function buildTemplate(client: ClientTemplateId, endpoint: string, token: string): string {
  const safeToken = token.trim() || 'YOUR_AGENT_TOKEN';
  if (client === 'claude_code') {
    return `claude mcp add --transport http solomast ${endpoint} \\\n  --header "Authorization: Bearer ${safeToken}"`;
  }
  if (client === 'cursor') {
    return JSON.stringify(
      {
        mcpServers: {
          solomast: {
            url: endpoint,
            headers: {
              Authorization: `Bearer ${safeToken}`,
            },
          },
        },
      },
      null,
      2,
    );
  }
  if (client === 'codex') {
    return `[mcp_servers.solomast]\nurl = "${endpoint}"\nbearer_token_env_var = "SOLOMAST_AGENT_TOKEN"\n\n# 在终端导出一次刚签发的令牌：\nexport SOLOMAST_AGENT_TOKEN="${safeToken}"`;
  }
  return `curl -sS -X POST "${endpoint}" \\\n  -H "Authorization: Bearer ${safeToken}" \\\n  -H "Content-Type: application/json" \\\n  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'`;
}

/** Interactive Remote MCP setup guide with real live endpoint testing and client snippets. */
export function McpSetupSection({
  agents,
  issuedToken,
  onCopy,
  onOpenCreateAgent,
}: McpSetupSectionProps) {
  const endpoint =
    typeof window !== 'undefined' ? `${window.location.origin}/mcp` : 'http://127.0.0.1:8080/mcp';

  const [template, setTemplate] = useState<ClientTemplateId>('claude_code');
  const [selectedAgentId, setSelectedAgentId] = useState(
    issuedToken?.agentId ?? agents[0]?.id ?? '',
  );
  const [tokenInput, setTokenInput] = useState(issuedToken?.token ?? '');
  const [testing, setTesting] = useState(false);
  const [probe, setProbe] = useState<ProbeOutcome | null>(null);

  // Auto-fill the fresh one-time token right after creation or rotation.
  useEffect(() => {
    if (issuedToken) {
      setSelectedAgentId(issuedToken.agentId);
      setTokenInput(issuedToken.token);
      setProbe(null);
    }
  }, [issuedToken]);

  const code = buildTemplate(template, endpoint, tokenInput);

  const handleTestConnection = async () => {
    const token = tokenInput.trim();
    if (!token) {
      setProbe({ ok: false, summary: '请先粘贴刚签发的访问令牌，再测试连接。', tools: [] });
      return;
    }
    setTesting(true);
    setProbe(null);
    try {
      const initRes = await fetch('/mcp', {
        method: 'POST',
        headers: {
          Authorization: `Bearer ${token}`,
          'Content-Type': 'application/json',
        },
        body: JSON.stringify({
          jsonrpc: '2.0',
          id: 1,
          method: 'initialize',
          params: { protocolVersion: '2025-03-26' },
        }),
      });
      if (!initRes.ok) {
        const errBody = (await initRes.json().catch(() => null)) as { message?: string } | null;
        setProbe({
          ok: false,
          summary: errBody?.message || `认证未通过（状态码 ${initRes.status}）`,
          tools: [],
        });
        return;
      }

      const listRes = await fetch('/mcp', {
        method: 'POST',
        headers: {
          Authorization: `Bearer ${token}`,
          'Content-Type': 'application/json',
        },
        body: JSON.stringify({ jsonrpc: '2.0', id: 2, method: 'tools/list' }),
      });
      const listJson = (await listRes.json()) as {
        result?: { tools?: Array<{ name: string }> };
      };
      const toolNames = (listJson.result?.tools ?? []).map((t) => t.name);
      setProbe({
        ok: true,
        summary: `连接成功 · 当前凭证已开放 ${toolNames.length} 个授权工具`,
        tools: toolNames,
      });
    } catch {
      setProbe({ ok: false, summary: '无法连接服务端，请确认主服务正在运行。', tools: [] });
    } finally {
      setTesting(false);
    }
  };

  return (
    <div className="space-y-4">
      <SurfaceCard className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 className="text-[14px] font-semibold text-[var(--sm-text)]">远程 MCP 接入地址</h3>
            <p className="text-[12px] text-[var(--sm-text-muted)]">
              所有外部编程助手统一通过独立令牌接入，支持随时按项目调整或停用。
            </p>
          </div>
          <Button variant="primary" size="sm" onClick={onOpenCreateAgent}>
            签发新凭证
          </Button>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <code className="sm-mono flex-1 truncate rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-code)] px-3 py-2 text-[12.5px] text-[var(--sm-text)]">
            {endpoint}
          </code>
          <Button variant="secondary" size="sm" onClick={() => onCopy('接入地址', endpoint)}>
            复制地址
          </Button>
        </div>

        <div className="grid grid-cols-1 gap-3 border-t border-[var(--sm-hairline)] pt-3.5 md:grid-cols-[220px_1fr_auto] md:items-end">
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">
              选择 Agent 身份
            </span>
            <PopoverSelect
              ariaLabel="选择 Agent 身份"
              fullWidth
              value={selectedAgentId}
              options={
                agents.length > 0
                  ? agents.map((a) => ({
                      id: a.id,
                      label: a.name,
                      description: a.revokedAt ? '已停用' : `令牌 ${a.tokenHint}`,
                    }))
                  : [{ id: '', label: '暂无 Agent', description: '请先签发凭证' }]
              }
              onChange={setSelectedAgentId}
            />
          </div>

          <label className="block space-y-1.5">
            <span className="text-[12px] font-medium text-[var(--sm-text)]">
              临时填入令牌（仅用于本页生成配置与连通测试）
            </span>
            <input
              type="password"
              value={tokenInput}
              onChange={(e) => setTokenInput(e.target.value)}
              placeholder="粘贴刚签发的 sm_agt_... 令牌"
              className="sm-mono h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[12.5px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
            />
          </label>

          <Button
            variant="secondary"
            size="sm"
            className="h-9"
            disabled={testing}
            onClick={() => void handleTestConnection()}
          >
            {testing ? '测试中…' : '测试连接'}
          </Button>
        </div>

        {probe ? (
          <div
            className={`rounded-[var(--sm-radius-md)] border px-3 py-2 text-[12px] ${
              probe.ok
                ? 'border-[var(--sm-tint-emerald-border)] bg-[var(--sm-tint-emerald-bg)] text-[var(--sm-tint-emerald-fg)]'
                : 'border-[var(--sm-tint-rose-border)] bg-[var(--sm-tint-rose-bg)] text-[var(--sm-tint-rose-fg)]'
            }`}
          >
            <p className="font-medium">{probe.summary}</p>
            {probe.tools.length > 0 ? (
              <p className="sm-mono mt-1 text-[11.5px] opacity-90">{probe.tools.join(' · ')}</p>
            ) : null}
          </div>
        ) : null}
      </SurfaceCard>

      <SurfaceCard className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <SegmentedControl
            ariaLabel="切换客户端接入模板"
            value={template}
            onChange={setTemplate}
            options={[
              { id: 'claude_code', label: 'Claude Code' },
              { id: 'cursor', label: 'Cursor' },
              { id: 'codex', label: 'Codex' },
              { id: 'curl', label: '命令行验证' },
            ]}
          />
          <Button variant="secondary" size="sm" onClick={() => onCopy('配置代码', code)}>
            复制配置
          </Button>
        </div>
        <pre className="sm-mono overflow-x-auto whitespace-pre-wrap break-all rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-code)] p-3.5 text-[12px] leading-[1.6] text-[var(--sm-text)]">
          {code}
        </pre>
      </SurfaceCard>

      <div className="grid grid-cols-1 gap-3.5 md:grid-cols-2">
        {CAPABILITIES.map((block) => (
          <SurfaceCard key={block.group} className="space-y-2">
            <div className="flex items-center justify-between">
              <h4 className="text-[13px] font-semibold text-[var(--sm-text)]">{block.group}</h4>
              <Badge tone="neutral">{block.items.length} 项</Badge>
            </div>
            <ul className="space-y-1 text-[12.5px] text-[var(--sm-text-muted)]">
              {block.items.map((item) => (
                <li key={item}>· {item}</li>
              ))}
            </ul>
          </SurfaceCard>
        ))}
      </div>
    </div>
  );
}
