import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';

export interface McpSetupSectionProps {
  onCopy: (label: string) => void;
}

const SNIPPETS = [
  {
    id: 'stdio',
    title: '本地 stdio MCP（推荐 · Claude Code / Codex / Cursor）',
    badge: '本机无明文 Cookie',
    note: '由本机 Go CLI 代理认证并向主面板汇报项目进度、读取项目记忆与创建发布预演。',
    code: `{
  "mcpServers": {
    "solomast": {
      "command": "solomast",
      "args": ["mcp", "stdio", "--workspace", "wks_01j8k2a0"]
    }
  }
}`,
  },
  {
    id: 'remote',
    title: '远程 Streamable HTTP MCP（无本地 CLI 环境）',
    badge: '独立短期 Token',
    note: '按项目与设备单独签发受限令牌，支持随时 1 秒内紧急吊销。',
    code: `curl -X POST https://panel.xiaoke.dev/mcp \\
  -H "Authorization: Bearer sm_agt_••••••••9f2a" \\
  -H "Content-Type: application/json"`,
  },
  {
    id: 'cli',
    title: 'Go CLI 项目初始化与状态汇报',
    badge: '.solomast.yaml',
    note: '在任意老项目根目录运行即可完成去重接入与交接简报同步。',
    code: `solomast login --panel https://panel.xiaoke.dev/s/8k4m-9x2p
solomast project attach --dir .
solomast handover push --note "完成死信重试队列与单测"`,
  },
] as const;

/** Copyable local stdio MCP, remote MCP, and Go CLI integration templates. */
export function McpSetupSection({ onCopy }: McpSetupSectionProps) {
  return (
    <div className="space-y-4">
      {SNIPPETS.map((item) => (
        <SurfaceCard key={item.id} className="space-y-3">
          <SectionHeader
            title={item.title}
            subtitle={item.note}
            badge={<Badge tone="accent">{item.badge}</Badge>}
            action={
              <Button variant="secondary" size="sm" onClick={() => onCopy(item.title)}>
                复制配置
              </Button>
            }
          />
          <pre className="sm-mono overflow-x-auto whitespace-pre-wrap break-all rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-code)] p-3 text-[11.5px] leading-[1.6] text-[var(--sm-text)]">
            {item.code}
          </pre>
        </SurfaceCard>
      ))}
    </div>
  );
}
