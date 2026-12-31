import type { ExternalAgent } from '@solomast/api-client';
import type {
  AgentAdapterId,
  AgentMcpPlan,
  DetectedAgent,
  SkillSyncStatus,
} from '@solomast/desktop-bridge';
import { useCallback, useEffect, useState } from 'react';

import { useDesktopBridge } from '../../../../core/desktop-context';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { useToastStore } from '../../../../shared/hooks/use-toast';

interface Props {
  endpoint: string;
  issued: { agent: ExternalAgent; token: string } | null;
}

const CLIENT_TO_ADAPTER: Record<ExternalAgent['clientType'], AgentAdapterId> = {
  codex: 'codex',
  claude_code: 'claude_code',
  cursor: 'cursor',
  custom: 'gemini',
};

/**
 * Desktop-only enhancement inside the Agent Credentials page: detects local
 * Codex / Claude Code / Gemini / Cursor installations, shows auto-linked
 * official SoloMast Skill status, and writes MCP configs with diff preview + backup.
 */
export function DesktopAgentAutoSetup({ endpoint, issued }: Props) {
  const desktop = useDesktopBridge();
  const showToast = useToastStore((s) => s.show);
  const [agents, setAgents] = useState<DetectedAgent[]>([]);
  const [skillStatus, setSkillStatus] = useState<SkillSyncStatus | null>(null);
  const [showSkillPreview, setShowSkillPreview] = useState(false);
  const [selected, setSelected] = useState<AgentAdapterId>(
    issued ? CLIENT_TO_ADAPTER[issued.agent.clientType] : 'codex',
  );
  const [useEnvVar, setUseEnvVar] = useState(!issued?.token);
  const [plan, setPlan] = useState<AgentMcpPlan | null>(null);
  const [busy, setBusy] = useState(false);

  const refresh = useCallback(async () => {
    if (!desktop) return;
    try {
      const [detected, skills] = await Promise.all([
        desktop.agents.detect(),
        desktop.agents.getSkillStatus(),
      ]);
      setAgents(detected);
      setSkillStatus(skills);
    } catch {
      // Keep page usable if local filesystem probing fails.
    }
  }, [desktop]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  useEffect(() => {
    if (issued) {
      setSelected(CLIENT_TO_ADAPTER[issued.agent.clientType]);
      setUseEnvVar(false);
      setPlan(null);
    }
  }, [issued]);

  if (!desktop) {
    return null;
  }

  async function handlePreview() {
    if (!desktop) return;
    setBusy(true);
    try {
      const nextPlan = await desktop.agents.planMcp({
        adapterId: selected,
        endpoint,
        token: useEnvVar ? undefined : issued?.token,
        useEnvVar: useEnvVar || !issued?.token,
      });
      setPlan(nextPlan);
    } catch (err) {
      showToast(err instanceof Error ? err.message : '生成配置预览失败');
    } finally {
      setBusy(false);
    }
  }

  async function handleApply() {
    if (!desktop) return;
    setBusy(true);
    try {
      const res = await desktop.agents.applyMcp({
        adapterId: selected,
        endpoint,
        token: useEnvVar ? undefined : issued?.token,
        useEnvVar: useEnvVar || !issued?.token,
      });
      showToast(res.backupPath ? `${res.summary}（已自动备份）` : res.summary);
      setPlan(null);
      await refresh();
    } catch (err) {
      showToast(err instanceof Error ? err.message : '写入本机配置失败');
    } finally {
      setBusy(false);
    }
  }

  async function handleSyncSkills() {
    if (!desktop) return;
    setBusy(true);
    try {
      const next = await desktop.agents.syncSkills();
      setSkillStatus(next);
      const linkedCount = next.linkedTargets.filter((t) => t.linked).length;
      showToast(`已将官方 SoloMast Skill v${next.version} 自动同步到 ${linkedCount} 个本机 Agent`);
      await refresh();
    } catch (err) {
      showToast(err instanceof Error ? err.message : '同步官方 Skill 失败');
    } finally {
      setBusy(false);
    }
  }

  const linkedSkillCount = skillStatus?.linkedTargets.filter((item) => item.linked).length ?? 0;

  return (
    <div className="space-y-3 border-t border-[var(--sm-hairline)] pt-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <p className="text-[12.5px] font-semibold text-[var(--sm-text)]">
            桌面端自动配置与官方 Skill（开箱即用）
          </p>
          <p className="text-[11.5px] text-[var(--sm-text-muted)]">
            客户端启动时已自动将官方 SoloMast Skill 软链至本机已装 Agent，支持一键同步 MCP
            配置（自动备份）。
          </p>
        </div>
        <div className="flex items-center gap-1.5">
          <Button
            size="sm"
            variant="ghost"
            disabled={busy}
            onClick={() => setShowSkillPreview((prev) => !prev)}
          >
            {showSkillPreview ? '收起 Skill' : '查看 Skill'}
          </Button>
          <Button
            size="sm"
            variant="secondary"
            disabled={busy}
            onClick={() => void handleSyncSkills()}
          >
            同步全部 Skill（{linkedSkillCount}）
          </Button>
          <Button size="sm" variant="ghost" disabled={busy} onClick={() => void refresh()}>
            重新检测
          </Button>
        </div>
      </div>

      {showSkillPreview && skillStatus ? (
        <div className="space-y-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-3">
          <div className="flex flex-wrap items-center justify-between gap-2 text-[11.5px]">
            <span className="font-medium text-[var(--sm-text)]">
              权威技能目录（v{skillStatus.version} · Agent 运行 `solomast skill` 获取实时指南）
            </span>
            <span className="sm-mono text-[var(--sm-text-muted)]">{skillStatus.canonicalDir}</span>
          </div>
          <div className="flex flex-wrap gap-1.5">
            {skillStatus.linkedTargets.map((target) => (
              <Badge key={target.id} tone={target.linked ? 'ok' : 'neutral'}>
                {target.label}：
                {target.linked ? '已自动软链' : target.installed ? '未链接' : '未安装'}
              </Badge>
            ))}
          </div>
          <pre className="sm-mono max-h-44 overflow-auto rounded bg-[var(--sm-bg-shell)] p-2 text-[11px] leading-relaxed">
            {skillStatus.bootstrapMarkdown}
          </pre>
        </div>
      ) : null}

      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
        {agents.map((item) => (
          <button
            key={item.id}
            type="button"
            onClick={() => {
              setSelected(item.id);
              setPlan(null);
            }}
            className={`cursor-pointer rounded-[var(--sm-radius-md)] border px-3 py-2 text-left transition ${
              selected === item.id
                ? 'border-[var(--sm-accent)] bg-[var(--sm-bg-well)]'
                : 'border-[var(--sm-hairline)] hover:border-[var(--sm-border-hover)]'
            }`}
          >
            <div className="flex items-center justify-between gap-2">
              <span className="text-[12.5px] font-medium text-[var(--sm-text)]">{item.label}</span>
              <div className="flex flex-wrap items-center gap-1">
                <Badge tone={item.installed ? 'ok' : 'neutral'}>
                  {item.installed ? '已检测' : '未发现'}
                </Badge>
                {item.mcpConfigured ? <Badge tone="accent">MCP 已配</Badge> : null}
                {item.skillInstalled ? (
                  <Badge tone="ok">Skill {item.skillVersion ?? '已就绪'}</Badge>
                ) : null}
              </div>
            </div>
            <p className="sm-mono mt-1 truncate text-[11px] text-[var(--sm-text-muted)]">
              {item.configPath}
            </p>
          </button>
        ))}
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2">
        <label className="flex items-center gap-2 text-[12px] text-[var(--sm-text-muted)]">
          <input
            type="checkbox"
            checked={useEnvVar || !issued?.token}
            disabled={!issued?.token}
            onChange={(event) => {
              setUseEnvVar(event.target.checked);
              setPlan(null);
            }}
          />
          <span>
            {issued?.token
              ? '使用环境变量 SOLOMAST_AGENT_TOKEN（取消勾选则直接写入本次签发令牌）'
              : '使用环境变量 SOLOMAST_AGENT_TOKEN（新建或轮换令牌后可直接一键写入明文令牌）'}
          </span>
        </label>
        <div className="flex items-center gap-2">
          <Button
            size="sm"
            variant="secondary"
            disabled={busy}
            onClick={() => void handlePreview()}
          >
            预览 MCP 差异
          </Button>
          <Button size="sm" variant="primary" disabled={busy} onClick={() => void handleApply()}>
            一键写入 MCP 配置
          </Button>
        </div>
      </div>

      {plan ? (
        <div className="space-y-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-3">
          <div className="flex items-center justify-between gap-2 text-[11.5px]">
            <span className="font-medium text-[var(--sm-text)]">{plan.summary}</span>
            <span className="sm-mono text-[var(--sm-text-muted)]">{plan.configPath}</span>
          </div>
          <pre className="sm-mono max-h-48 overflow-auto rounded bg-[var(--sm-bg-shell)] p-2 text-[11px] leading-relaxed">
            {plan.previewAfter}
          </pre>
        </div>
      ) : null}
    </div>
  );
}
