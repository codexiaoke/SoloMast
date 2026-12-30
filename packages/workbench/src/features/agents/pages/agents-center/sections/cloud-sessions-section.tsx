import type { AiModel, HarnessSession, HarnessSessionDetailResponse } from '@solomast/api-client';
import { useEffect, useState } from 'react';

import { subscribeHarnessDelta } from '../../../../../core/harness-stream';
import { PlusIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import {
  DetailPanelSkeleton,
  ListRowsSkeleton,
} from '../../../../../shared/components/ui/skeleton';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { CloudSessionMessages } from './cloud-session-messages';

export interface CloudSessionsSectionProps {
  models: readonly AiModel[];
  sessions: readonly HarnessSession[];
  selectedSessionId: string;
  sessionDetail: HarnessSessionDetailResponse | undefined;
  loadingList: boolean;
  loadingDetail: boolean;
  creatingSession: boolean;
  sendingMessage: boolean;
  compactingSession: boolean;
  onSelectSession: (sessionId: string) => void;
  onCreateSession: (modelId: string, title: string) => void;
  onSendMessage: (sessionId: string, content: string, pinned: boolean) => void;
  onSwitchModel: (sessionId: string, modelId: string) => void;
  onCompactSession: (sessionId: string) => void;
}

/** Real Go-native Cloud Harness sessions workspace with streaming deltas, model switching, and compaction. */
export function CloudSessionsSection({
  models,
  sessions,
  selectedSessionId,
  sessionDetail,
  loadingList,
  loadingDetail,
  creatingSession,
  sendingMessage,
  compactingSession,
  onSelectSession,
  onCreateSession,
  onSendMessage,
  onSwitchModel,
  onCompactSession,
}: CloudSessionsSectionProps) {
  const [newTitle, setNewTitle] = useState('');
  const [newModelId, setNewModelId] = useState('');
  const [draft, setDraft] = useState('');
  const [pinMessage, setPinMessage] = useState(false);
  const [streamedText, setStreamedText] = useState('');

  const enabledModels = models.filter((m) => m.enabled);
  const effectiveNewModelId = newModelId || enabledModels[0]?.id || '';
  const modelMap = new Map(models.map((m) => [m.id, m]));

  // Subscribe to live harness.delta SSE tokens for the currently active session.
  useEffect(() => {
    setStreamedText('');
    if (!selectedSessionId) return;
    return subscribeHarnessDelta(selectedSessionId, (chunk) => {
      setStreamedText((prev) => prev + chunk.delta);
    });
  }, [selectedSessionId]);

  useEffect(() => {
    if (!sendingMessage) setStreamedText('');
  }, [sendingMessage]);

  const handleSend = (event: React.FormEvent) => {
    event.preventDefault();
    const cleaned = draft.trim();
    if (!cleaned || !selectedSessionId || sendingMessage) return;
    setStreamedText('');
    onSendMessage(selectedSessionId, cleaned, pinMessage);
    setDraft('');
    setPinMessage(false);
  };

  const activeSession = sessionDetail?.session;

  return (
    <div className="space-y-4">
      <SurfaceCard className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <p className="text-[13px] font-semibold text-[var(--sm-text)]">
            云端只读助手（私有会话）
          </p>
          <p className="mt-0.5 text-[12px] text-[var(--sm-text-muted)]">
            仅可查阅想法、项目信息与公开资料；支持同会话手动切换模型与上下文压缩，原始记录完整保留。
          </p>
        </div>
        <Badge tone="ok">只读安全隔离</Badge>
      </SurfaceCard>

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-[300px_minmax(0,1fr)]">
        <SurfaceCard className="space-y-3">
          <SectionHeader title="我的私有会话" subtitle={`共 ${sessions.length} 条`} />

          <div className="space-y-2 border-b border-[var(--sm-hairline)] pb-3">
            <input
              type="text"
              value={newTitle}
              onChange={(event) => setNewTitle(event.target.value)}
              placeholder="会话标题（可选）"
              className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 py-1.5 text-[12px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
            />
            {enabledModels.length > 0 ? (
              <PopoverSelect
                ariaLabel="选择新建会话模型"
                prefixLabel="模型"
                compact
                value={effectiveNewModelId}
                options={enabledModels.map((m) => ({ id: m.id, label: m.name }))}
                onChange={setNewModelId}
                className="w-full"
              />
            ) : (
              <p className="text-[11.5px] text-[var(--sm-tint-amber-fg)]">
                请先在「模型管理」注册并启用一个 AI 模型。
              </p>
            )}
            <Button
              variant="primary"
              size="sm"
              className="w-full"
              disabled={!effectiveNewModelId || creatingSession}
              onClick={() => {
                onCreateSession(effectiveNewModelId, newTitle.trim() || '云端只读分析会话');
                setNewTitle('');
              }}
            >
              <PlusIcon size={13} />
              {creatingSession ? '创建中…' : '新建云端会话'}
            </Button>
          </div>

          {loadingList ? (
            <ListRowsSkeleton rows={3} />
          ) : sessions.length === 0 ? (
            <p className="py-4 text-center text-[12px] text-[var(--sm-text-muted)]">
              暂无会话，新建会话或从想法池触发调研即可开始。
            </p>
          ) : (
            <ul className="space-y-1.5">
              {sessions.map((session) => {
                const active = session.id === selectedSessionId;
                const model = modelMap.get(session.modelId);
                return (
                  <li key={session.id}>
                    <button
                      type="button"
                      onClick={() => onSelectSession(session.id)}
                      className={
                        active
                          ? 'w-full cursor-pointer rounded-[var(--sm-radius-md)] border border-[var(--sm-tint-indigo-border)] bg-[var(--sm-tint-indigo-bg)] px-3 py-2 text-left'
                          : 'w-full cursor-pointer rounded-[var(--sm-radius-md)] border border-transparent bg-[var(--sm-bg-well)] px-3 py-2 text-left hover:border-[var(--sm-hairline-strong)]'
                      }
                    >
                      <p className="truncate text-[12.5px] font-medium text-[var(--sm-text)]">
                        {session.title}
                      </p>
                      <div className="mt-1 flex items-center justify-between gap-2 text-[11px] text-[var(--sm-text-muted)]">
                        <span className="truncate">{model?.name ?? session.modelId}</span>
                        <span className="sm-mono">{session.totalTokens} tok</span>
                      </div>
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
        </SurfaceCard>

        <SurfaceCard className="flex min-h-[420px] flex-col gap-3">
          {!selectedSessionId || !activeSession ? (
            loadingDetail ? (
              <DetailPanelSkeleton />
            ) : (
              <div className="flex flex-1 items-center justify-center text-[12.5px] text-[var(--sm-text-muted)]">
                选择或新建一个私有云端会话开始只读分析。
              </div>
            )
          ) : (
            <>
              <SectionHeader
                title={activeSession.title}
                subtitle={`累计 ${activeSession.totalTokens} tokens · 已压缩至第 ${activeSession.compactedBeforeSeq} 条`}
                action={
                  <div className="flex flex-wrap items-center gap-2">
                    {enabledModels.length > 0 ? (
                      <PopoverSelect
                        ariaLabel="手动切换会话模型"
                        prefixLabel="模型"
                        compact
                        value={activeSession.modelId}
                        options={enabledModels.map((m) => ({ id: m.id, label: m.name }))}
                        onChange={(nextModelId) => onSwitchModel(activeSession.id, nextModelId)}
                      />
                    ) : null}
                    <Button
                      variant="secondary"
                      size="sm"
                      disabled={compactingSession}
                      onClick={() => onCompactSession(activeSession.id)}
                    >
                      {compactingSession ? '压缩中…' : '手动压缩'}
                    </Button>
                  </div>
                }
              />

              <CloudSessionMessages
                compactedSummary={activeSession.compactedSummary}
                messages={sessionDetail?.messages ?? []}
                sendingMessage={sendingMessage}
                streamedText={streamedText}
              />

              <form
                onSubmit={handleSend}
                className="space-y-2 border-t border-[var(--sm-hairline)] pt-3"
              >
                <textarea
                  rows={2}
                  value={draft}
                  onChange={(event) => setDraft(event.target.value)}
                  placeholder="输入要让只读云端 Harness 分析或检索的问题…"
                  className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12.5px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
                />
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <label className="flex cursor-pointer items-center gap-1.5 text-[11.5px] text-[var(--sm-text-muted)]">
                    <input
                      type="checkbox"
                      checked={pinMessage}
                      onChange={(event) => setPinMessage(event.target.checked)}
                      className="sm-checkbox"
                    />
                    <span>钉选本条约束（压缩上下文时原文保留）</span>
                  </label>
                  <Button
                    variant="primary"
                    size="sm"
                    type="submit"
                    disabled={!draft.trim() || sendingMessage}
                  >
                    {sendingMessage ? '生成中…' : '发送消息'}
                  </Button>
                </div>
              </form>
            </>
          )}
        </SurfaceCard>
      </div>
    </div>
  );
}
