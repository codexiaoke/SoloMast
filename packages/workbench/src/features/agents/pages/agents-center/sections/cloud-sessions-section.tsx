import type { AiModel, HarnessSession, HarnessSessionDetailResponse } from '@solomast/api-client';
import { useEffect, useState } from 'react';

import { subscribeHarnessDelta } from '../../../../../core/harness-stream';
import { PlusIcon } from '../../../../../shared/components/icons/glyphs';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import {
  DetailPanelSkeleton,
  ListRowsSkeleton,
} from '../../../../../shared/components/ui/skeleton';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { cn } from '../../../../../shared/lib/cn';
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

/** Focused private Cloud Sessions workspace keeping conversation content primary. */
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
  const [composerOpen, setComposerOpen] = useState(false);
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
    <div className="grid grid-cols-1 gap-4 xl:grid-cols-[280px_minmax(0,1fr)]">
      <SurfaceCard padded={false} className="flex flex-col overflow-hidden">
        <div className="flex items-center justify-between gap-2 border-b border-[var(--sm-hairline)] px-3.5 py-2.5">
          <span className="text-[13px] font-semibold text-[var(--sm-text)]">
            私有会话 ({sessions.length})
          </span>
          <Button
            variant={composerOpen ? 'ghost' : 'secondary'}
            size="sm"
            onClick={() => setComposerOpen((prev) => !prev)}
          >
            <PlusIcon size={12} />
            {composerOpen ? '收起' : '新建'}
          </Button>
        </div>

        {composerOpen ? (
          <div className="space-y-2.5 border-b border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3">
            <input
              type="text"
              value={newTitle}
              onChange={(event) => setNewTitle(event.target.value)}
              placeholder="会话标题（可选）"
              className="h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-stage)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
            />
            {enabledModels.length > 0 ? (
              <PopoverSelect
                ariaLabel="选择新建会话模型"
                value={effectiveNewModelId}
                options={enabledModels.map((m) => ({ id: m.id, label: m.name }))}
                onChange={setNewModelId}
                fullWidth
              />
            ) : (
              <p className="text-[11.5px] text-[var(--sm-tint-amber-fg)]">
                请先在「模型管理」启用一个 AI 模型。
              </p>
            )}
            <Button
              variant="primary"
              size="sm"
              className="w-full"
              disabled={!effectiveNewModelId || creatingSession}
              onClick={() => {
                onCreateSession(effectiveNewModelId, newTitle.trim() || '新对话');
                setNewTitle('');
                setComposerOpen(false);
              }}
            >
              {creatingSession ? '创建中…' : '创建会话'}
            </Button>
          </div>
        ) : null}

        {loadingList ? (
          <div className="p-3">
            <ListRowsSkeleton rows={3} />
          </div>
        ) : sessions.length === 0 ? (
          <p className="px-4 py-8 text-center text-[12px] text-[var(--sm-text-muted)]">
            暂无会话，点击右上角「新建」开始对话。
          </p>
        ) : (
          <ul className="divide-y divide-[var(--sm-hairline)]">
            {sessions.map((session) => {
              const active = session.id === selectedSessionId;
              const model = modelMap.get(session.modelId);
              return (
                <li key={session.id}>
                  <button
                    type="button"
                    onClick={() => onSelectSession(session.id)}
                    className={cn(
                      'w-full cursor-pointer px-3.5 py-3 text-left transition-colors',
                      active ? 'bg-[var(--sm-bg-selected)]' : 'hover:bg-[var(--sm-bg-hover)]',
                    )}
                  >
                    <p className="truncate text-[13px] font-medium text-[var(--sm-text)]">
                      {session.title}
                    </p>
                    <div className="mt-1 flex items-center justify-between gap-2 text-[11px] text-[var(--sm-text-muted)]">
                      <span className="truncate">{model?.name ?? '未命名模型'}</span>
                      <span className="sm-mono">{session.totalTokens} tok</span>
                    </div>
                  </button>
                </li>
              );
            })}
          </ul>
        )}
      </SurfaceCard>

      <SurfaceCard className="flex min-h-[460px] flex-col gap-3">
        {!selectedSessionId || !activeSession ? (
          loadingDetail ? (
            <DetailPanelSkeleton />
          ) : (
            <div className="flex flex-1 items-center justify-center text-[12.5px] text-[var(--sm-text-muted)]">
              选择左侧会话或新建对话开始。
            </div>
          )
        ) : (
          <>
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--sm-hairline)] pb-3">
              <div className="min-w-0">
                <h2 className="truncate text-[15px] font-semibold text-[var(--sm-text)]">
                  {activeSession.title}
                </h2>
                <p className="sm-mono mt-0.5 text-[11px] text-[var(--sm-text-muted)]">
                  {activeSession.totalTokens} tokens
                  {activeSession.compactedBeforeSeq > 0
                    ? ` · 已压缩前 ${activeSession.compactedBeforeSeq} 条`
                    : ''}
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                {enabledModels.length > 0 ? (
                  <PopoverSelect
                    ariaLabel="手动切换会话模型"
                    compact
                    align="right"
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
                  {compactingSession ? '压缩中…' : '压缩上下文'}
                </Button>
              </div>
            </div>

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
                placeholder="输入问题，按下方按钮发送…"
                className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
              />
              <div className="flex flex-wrap items-center justify-between gap-2">
                <label className="flex cursor-pointer items-center gap-1.5 text-[11.5px] text-[var(--sm-text-muted)]">
                  <input
                    type="checkbox"
                    checked={pinMessage}
                    onChange={(event) => setPinMessage(event.target.checked)}
                    className="sm-checkbox"
                  />
                  <span>钉选本条约束（压缩时保留原文）</span>
                </label>
                <Button
                  variant="primary"
                  size="sm"
                  type="submit"
                  disabled={!draft.trim() || sendingMessage}
                >
                  {sendingMessage ? '生成中…' : '发送'}
                </Button>
              </div>
            </form>
          </>
        )}
      </SurfaceCard>
    </div>
  );
}
