import { useEffect, useState } from 'react';

import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { cn } from '../../../../../shared/lib/cn';
import {
  ANA_INPUT_CLS,
  useAnalyticsSourceMutations,
  useProjectAnalyticsSource,
} from '../../../api/use-analytics';

/** Modal to configure per-project cookie-free telemetry source, rotate keys, and copy SDK snippets. */
export function AnalyticsSourceModal({
  open,
  workspaceId,
  projectId,
  onClose,
}: {
  open: boolean;
  workspaceId: string;
  projectId: string;
  onClose: () => void;
}) {
  const showToast = useToastStore((s) => s.show);
  const srcQ = useProjectAnalyticsSource(workspaceId, projectId, open);
  const mut = useAnalyticsSourceMutations(workspaceId);

  const [enabled, setEnabled] = useState(true);
  const [dailyLimit, setDailyLimit] = useState('50000');
  const [originsText, setOriginsText] = useState('');
  const [revealedKey, setRevealedKey] = useState('');

  useEffect(() => {
    if (!srcQ.data) return;
    setEnabled(srcQ.data.source.enabled);
    setDailyLimit(String(srcQ.data.source.dailyLimit));
    setOriginsText((srcQ.data.source.allowedOrigins ?? []).join('\n'));
    if (srcQ.data.ingestKey) setRevealedKey(srcQ.data.ingestKey);
  }, [srcQ.data]);

  const origin = typeof window !== 'undefined' ? window.location.origin : 'http://127.0.0.1:8080';
  const keySample = revealedKey || '<YOUR_TELEMETRY_KEY>';
  const curlSnippet = `curl -X POST "${origin}/api/v1/ingest/telemetry" \\
  -H "Content-Type: application/json" \\
  -H "X-SoloMast-Telemetry-Key: ${keySample}" \\
  -d '{"eventName":"app_open","distinctId":"install-001","releaseVersion":"1.2.0","platform":"macos","path":"/home"}'`;

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={`埋点接入配置 · ${srcQ.data?.source.projectName ?? ''}`}
      subtitle="无 Cookie 隐私友好采集：自动哈希匿名设备标识并过滤 URL 查询参数与敏感属性"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            关闭
          </Button>
          <Button
            disabled={!srcQ.data || mut.updateSourceMut.isPending}
            onClick={() => {
              const allowedOrigins = originsText
                .split('\n')
                .map((s) => s.trim())
                .filter(Boolean);
              mut.updateSourceMut.mutate(
                {
                  projectId,
                  body: {
                    enabled,
                    dailyLimit: Math.max(100, Number.parseInt(dailyLimit, 10) || 50000),
                    allowedOrigins,
                  },
                },
                {
                  onSuccess: () => {
                    showToast('埋点配置已保存');
                    onClose();
                  },
                  onError: (err) => showToast(err.message),
                },
              );
            }}
          >
            保存配置
          </Button>
        </>
      }
    >
      <div className="space-y-3.5">
        <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3 text-[12.5px]">
          <div className="flex items-center justify-between gap-2">
            <span className="font-medium text-[var(--sm-text)]">
              当前密钥前缀：{srcQ.data?.source.ingestKeyPrefix ?? '生成中…'}
            </span>
            <Button
              size="sm"
              variant="secondary"
              disabled={mut.rotateKeyMut.isPending}
              onClick={() =>
                mut.rotateKeyMut.mutate(projectId, {
                  onSuccess: (res) => {
                    if (res.ingestKey) setRevealedKey(res.ingestKey);
                    showToast('已轮换 Telemetry Key，旧密钥立即失效');
                  },
                  onError: (err) => showToast(err.message),
                })
              }
            >
              轮换密钥
            </Button>
          </div>
          {revealedKey ? (
            <div className="mt-2 flex items-center justify-between gap-2 rounded border border-[var(--sm-tint-amber-border)] bg-[var(--sm-bg-elevated)] px-2.5 py-1.5 font-mono text-[11.5px] text-[var(--sm-text)]">
              <span className="truncate">{revealedKey}</span>
              <Button
                size="sm"
                variant="ghost"
                onClick={() => {
                  void navigator.clipboard?.writeText(revealedKey);
                  showToast('完整密钥已复制（仅展示一次）');
                }}
              >
                复制
              </Button>
            </div>
          ) : null}
        </div>

        <button
          type="button"
          aria-pressed={enabled}
          onClick={() => setEnabled((v) => !v)}
          className={cn(
            'flex w-full cursor-pointer items-center justify-between rounded-[var(--sm-radius-md)] border px-3 py-2 text-left text-[12.5px]',
            enabled
              ? 'border-[var(--sm-accent-border)] bg-[var(--sm-accent-fill)] text-[var(--sm-accent-text)]'
              : 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] text-[var(--sm-text-muted)]',
          )}
        >
          <span>允许接收该项目事件上报</span>
          <span className="font-semibold">{enabled ? '已开启' : '已暂停'}</span>
        </button>

        <div className="grid gap-3 sm:grid-cols-2">
          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="ana-daily-limit"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              每日配额上限
            </label>
            <input
              id="ana-daily-limit"
              className={ANA_INPUT_CLS}
              value={dailyLimit}
              onChange={(e) => setDailyLimit(e.target.value)}
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">
              今日已收 / 限流丢弃
            </span>
            <div className="flex h-9 items-center font-mono text-[12.5px] text-[var(--sm-text-muted)]">
              {srcQ.data?.source.eventsToday ?? 0} / {srcQ.data?.source.droppedToday ?? 0}
            </div>
          </div>
        </div>

        <div className="flex flex-col gap-1.5">
          <label
            htmlFor="ana-allowed-origins"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            允许的浏览器 Origin 白名单（每行一个，留空不限制）
          </label>
          <textarea
            id="ana-allowed-origins"
            rows={2}
            className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-2.5 font-mono text-[12px] text-[var(--sm-text)] focus:border-[var(--sm-focus-ring)] focus:outline-none"
            value={originsText}
            onChange={(e) => setOriginsText(e.target.value)}
            placeholder="https://app.example.com"
          />
        </div>

        <div className="space-y-1">
          <div className="flex items-center justify-between">
            <span className="text-[12px] font-medium text-[var(--sm-text)]">快速上报示例</span>
            <Button
              size="sm"
              variant="ghost"
              onClick={() => {
                void navigator.clipboard?.writeText(curlSnippet);
                showToast('cURL 示例已复制');
              }}
            >
              复制命令
            </Button>
          </div>
          <pre className="overflow-x-auto rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-2.5 font-mono text-[11px] text-[var(--sm-text-muted)]">
            {curlSnippet}
          </pre>
        </div>
      </div>
    </Modal>
  );
}
