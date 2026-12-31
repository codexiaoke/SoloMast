import type { ErrorSource, UpsertErrorSourceRequest } from '@solomast/api-client';
import { useEffect, useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { cn } from '../../../../../shared/lib/cn';
import {
  buildIngestSnippet,
  ERROR_INPUT_CLS,
  ErrorSwitch,
  type SnippetStack,
} from '../../../components/error-controls';

export interface ErrorSourceDialogProps {
  open: boolean;
  projects: readonly { id: string; name: string }[];
  sources: readonly ErrorSource[];
  initialProjectId?: string;
  saving: boolean;
  rotating: boolean;
  sendingTest: boolean;
  revealedKey: string;
  onClose: () => void;
  onSave: (projectId: string, body: UpsertErrorSourceRequest) => void;
  onRotateKey: (projectId: string) => void;
  onSendTest: (projectId: string) => void;
}

const STACK_TABS: readonly { id: SnippetStack; label: string }[] = [
  { id: 'js', label: 'Web JS' },
  { id: 'go', label: 'Go' },
  { id: 'python', label: 'Python' },
  { id: 'curl', label: 'cURL' },
];

/** Per-project error collection setup modal with quota, one-time ingest key, and SDK snippets. */
export function ErrorSourceDialog({
  open,
  projects,
  sources,
  initialProjectId,
  saving,
  rotating,
  sendingTest,
  revealedKey,
  onClose,
  onSave,
  onRotateKey,
  onSendTest,
}: ErrorSourceDialogProps) {
  const toast = useToastStore((s) => s.show);
  const [projectId, setProjectId] = useState(initialProjectId || projects[0]?.id || '');
  const currentSource = sources.find((s) => s.projectId === projectId);

  const [enabled, setEnabled] = useState(currentSource?.enabled ?? true);
  const [dailyLimit, setDailyLimit] = useState(String(currentSource?.dailyLimit ?? 5000));
  const [retentionDays, setRetentionDays] = useState(String(currentSource?.retentionDays ?? 30));
  const [notifyOnNew, setNotifyOnNew] = useState(currentSource?.notifyOnNew ?? true);
  const [notifyOnRegression, setNotifyOnRegression] = useState(
    currentSource?.notifyOnRegression ?? true,
  );
  const [stack, setStack] = useState<SnippetStack>('js');

  // Re-sync form inputs whenever the user switches the selected project.
  useEffect(() => {
    setEnabled(currentSource?.enabled ?? true);
    setDailyLimit(String(currentSource?.dailyLimit ?? 5000));
    setRetentionDays(String(currentSource?.retentionDays ?? 30));
    setNotifyOnNew(currentSource?.notifyOnNew ?? true);
    setNotifyOnRegression(currentSource?.notifyOnRegression ?? true);
  }, [currentSource]);

  const projectOptions = projects.map((p) => ({ id: p.id, label: p.name }));
  const origin = typeof window !== 'undefined' ? window.location.origin : 'http://127.0.0.1:8080';
  const snippet = buildIngestSnippet(stack, origin, revealedKey);

  const copyText = async (text: string, label: string) => {
    try {
      await navigator.clipboard.writeText(text);
      toast(`已复制${label}`);
    } catch {
      toast('复制失败，请手动选中复制');
    }
  };

  const handleSave = (e: React.FormEvent) => {
    e.preventDefault();
    if (!projectId) return;
    onSave(projectId, {
      enabled,
      dailyLimit: Number.parseInt(dailyLimit, 10) || 5000,
      retentionDays: Number.parseInt(retentionDays, 10) || 30,
      sampleRate: 1,
      notifyOnNew,
      notifyOnRegression,
    });
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="项目异常采集与 SDK 接入"
      subtitle="按项目独立签发上报密钥，接收端自动过滤敏感凭证与个人联系方式。"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            关闭
          </Button>
          {currentSource ? (
            <Button
              variant="secondary"
              disabled={sendingTest}
              onClick={() => onSendTest(projectId)}
            >
              {sendingTest ? '发送中…' : '发送测试异常'}
            </Button>
          ) : null}
          <Button type="submit" form="error-source-form" disabled={saving || !projectId}>
            {saving ? '保存中…' : currentSource ? '保存配置' : '开启采集并生成密钥'}
          </Button>
        </>
      }
    >
      <form id="error-source-form" onSubmit={handleSave} className="space-y-4">
        <div className="space-y-1.5">
          <span className="block text-[12px] font-medium text-[var(--sm-text)]">选择项目</span>
          <PopoverSelect
            ariaLabel="选择需要配置异常采集的项目"
            fullWidth
            value={projectId}
            options={projectOptions}
            onChange={setProjectId}
          />
        </div>

        {currentSource ? (
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3.5 py-2.5 text-[12px]">
            <div className="space-y-0.5">
              <div className="flex items-center gap-2">
                <span className="text-[var(--sm-text-muted)]">当前密钥前缀</span>
                <code className="sm-mono font-medium text-[var(--sm-text)]">
                  {currentSource.ingestKeyPrefix}…
                </code>
                <Badge tone={currentSource.enabled ? 'ok' : 'neutral'}>
                  {currentSource.enabled ? '采集中' : '已暂停'}
                </Badge>
              </div>
              <div className="text-[11.5px] text-[var(--sm-text-muted)]">
                今日已接收 {currentSource.eventsToday} / {currentSource.dailyLimit} 条
                {currentSource.droppedToday > 0
                  ? ` · 超限丢弃 ${currentSource.droppedToday} 条`
                  : ''}
              </div>
            </div>
            <Button
              variant="secondary"
              size="sm"
              disabled={rotating}
              onClick={() => onRotateKey(projectId)}
            >
              {rotating ? '轮换中…' : '轮换密钥'}
            </Button>
          </div>
        ) : null}

        {revealedKey ? (
          <div className="space-y-1.5 rounded-[var(--sm-radius-lg)] border border-[var(--sm-tint-emerald-border)] bg-[var(--sm-tint-emerald-bg)] p-3 text-[12px]">
            <div className="flex items-center justify-between gap-2">
              <span className="font-semibold text-[var(--sm-tint-emerald-fg)]">
                一次性上报密钥（关闭弹窗后不再显示明文）
              </span>
              <Button
                variant="secondary"
                size="sm"
                onClick={() => void copyText(revealedKey, '上报密钥')}
              >
                复制密钥
              </Button>
            </div>
            <code className="sm-mono block break-all text-[12px] text-[var(--sm-text)]">
              {revealedKey}
            </code>
          </div>
        ) : null}

        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
          <div className="space-y-1.5">
            <label
              htmlFor="esrc-daily"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              每日事件上限
            </label>
            <input
              id="esrc-daily"
              type="number"
              min={100}
              max={500000}
              value={dailyLimit}
              onChange={(e) => setDailyLimit(e.target.value)}
              className={ERROR_INPUT_CLS}
            />
          </div>
          <div className="space-y-1.5">
            <label
              htmlFor="esrc-retain"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              事件保留天数
            </label>
            <input
              id="esrc-retain"
              type="number"
              min={1}
              max={365}
              value={retentionDays}
              onChange={(e) => setRetentionDays(e.target.value)}
              className={ERROR_INPUT_CLS}
            />
          </div>
        </div>

        <div className="space-y-2">
          <ErrorSwitch
            checked={enabled}
            onChange={setEnabled}
            label="开启异常上报采集"
            description="关闭后拒绝新的外部事件上报，保留历史异常记录。"
          />
          <ErrorSwitch
            checked={notifyOnNew}
            onChange={setNotifyOnNew}
            label="新异常自动通知"
            description="首次出现新问题时推送到统一消息中心与已配置的外部通知渠道。"
          />
          <ErrorSwitch
            checked={notifyOnRegression}
            onChange={setNotifyOnRegression}
            label="已修复异常复发告警"
            description="在修复版本或后续版本重新出现时立即标记复发并告警。"
          />
        </div>

        <div className="space-y-2 border-t border-[var(--sm-hairline)] pt-3.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="inline-flex rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-0.5">
              {STACK_TABS.map((t) => (
                <button
                  key={t.id}
                  type="button"
                  onClick={() => setStack(t.id)}
                  className={cn(
                    'cursor-pointer rounded-[var(--sm-radius-sm)] px-2.5 py-1 text-[11.5px] font-medium transition-colors',
                    stack === t.id
                      ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)]'
                      : 'text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]',
                  )}
                >
                  {t.label}
                </button>
              ))}
            </div>
            <Button
              variant="secondary"
              size="sm"
              onClick={() => void copyText(snippet, '接入代码')}
            >
              复制接入代码
            </Button>
          </div>
          <pre className="sm-mono max-h-[190px] overflow-auto rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-shell)] p-3 text-[11.5px] leading-[1.55] text-[var(--sm-text)]">
            {snippet}
          </pre>
        </div>
      </form>
    </Modal>
  );
}
