import { useState } from 'react';

import { SparkIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';

interface CloudSessionItem {
  id: string;
  title: string;
  model: string;
  scope: string;
  contextPct: number;
  status: 'running' | 'completed';
  updatedAt: string;
  summary: string;
}

const INITIAL_SESSIONS: readonly CloudSessionItem[] = [
  {
    id: 'ses_01j8r2a',
    title: '想法池专项调研：嵌入式更新日志开源替代品对比',
    model: 'gemini-2.5-pro',
    scope: '仅读取 idea_01j8a4m + 只读公网检索',
    contextPct: 48,
    status: 'running',
    updatedAt: '正在后台运行（65%）',
    summary: '已收集 9 条开源项目与定价来源，即将生成带来源溯源的 Markdown 报告。',
  },
  {
    id: 'ses_01j8r1b',
    title: '想法池对比重查：Markdown 本地优先 S3 同步 CLI（v2）',
    model: 'gemini-2.5-pro',
    scope: '仅读取 idea_01j8a1x（含 11 月 v1 报告）',
    contextPct: 72,
    status: 'completed',
    updatedAt: '今天 21:15',
    summary: '输出 v2 差异报告，标明 NoteMesh 官网 502 待核实，未作未经证实的结论。',
  },
  {
    id: 'ses_01j8d9c',
    title: '单会话日志排障：分析 home-mac-mini frp 重连波动',
    model: 'claude-sonnet-4-5',
    scope: '只读脱敏日志（无部署与修改权限）',
    contextPct: 31,
    status: 'completed',
    updatedAt: '今天 21:24',
    summary: '确认为家庭宽带 PPPoE 租约续期引发 12 秒闪断，离线提示页已按策略兜底。',
  },
];

export interface CloudSessionsSectionProps {
  onCompressSession: (title: string) => void;
}

/** Go-native lightweight Cloud Harness sessions monitor with manual context compression. */
export function CloudSessionsSection({ onCompressSession }: CloudSessionsSectionProps) {
  const [sessions, setSessions] = useState<CloudSessionItem[]>([...INITIAL_SESSIONS]);

  const compress = (sessionId: string, title: string) => {
    setSessions((prev) =>
      prev.map((item) =>
        item.id === sessionId
          ? { ...item, contextPct: Math.max(18, Math.round(item.contextPct * 0.45)) }
          : item,
      ),
    );
    onCompressSession(title);
  };

  return (
    <div className="space-y-4">
      <SurfaceCard className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <p className="text-[13px] font-semibold text-[var(--sm-text)]">
            内置 Go 原生轻量云端 Harness（零 Node.js 运行时依赖）
          </p>
          <p className="mt-0.5 text-[12px] text-[var(--sm-text-muted)]">
            仅开放只读调研、脱敏日志分析与报告保存工具；绝不持有部署、改库或宿主机管理员权限。
          </p>
        </div>
        <Badge tone="ok">只读工具网关隔离</Badge>
      </SurfaceCard>

      <div className="space-y-3">
        {sessions.map((session) => (
          <SurfaceCard key={session.id} className="space-y-3">
            <SectionHeader
              title={session.title}
              subtitle={session.summary}
              badge={
                <Badge tone={session.status === 'running' ? 'accent' : 'ok'}>
                  <SparkIcon size={11} />
                  {session.status === 'running' ? '后台运行中' : '已完成沉淀'}
                </Badge>
              }
              action={
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => compress(session.id, session.title)}
                >
                  手动压缩上下文 ({session.contextPct}%)
                </Button>
              }
            />
            <div className="space-y-1.5">
              <div className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--sm-bg-well)]">
                <div
                  style={{ width: `${session.contextPct}%` }}
                  className="h-full rounded-full bg-[var(--sm-chart-indigo)] transition-all"
                />
              </div>
              <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-[var(--sm-text-muted)]">
                <div className="flex flex-wrap items-center gap-1.5">
                  <PropPill mono>{session.model}</PropPill>
                  <PropPill>{session.scope}</PropPill>
                </div>
                <span className="sm-mono">{session.updatedAt}</span>
              </div>
            </div>
          </SurfaceCard>
        ))}
      </div>
    </div>
  );
}
