import type { Project } from '@solomast/api-client';
import { useEffect, useState } from 'react';

import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { cn } from '../../../../../shared/lib/cn';
import { LOG_INPUT_CLS, useLogSourceMutations, useProjectLogSource } from '../../../api/use-logs';

/** Modal to configure per-project structured log ingest keys, retention days, and batch curl snippet. */
export function LogSourceModal({
  open,
  workspaceId,
  projects,
  initialProjectId,
  onClose,
}: {
  open: boolean;
  workspaceId: string;
  projects: Project[];
  initialProjectId?: string;
  onClose: () => void;
}) {
  const showToast = useToastStore((s) => s.show);
  const [projectId, setProjectId] = useState(initialProjectId || projects[0]?.id || '');
  const effectiveProjectId = projectId || initialProjectId || projects[0]?.id || '';
  const srcQ = useProjectLogSource(
    workspaceId,
    effectiveProjectId,
    open && Boolean(effectiveProjectId),
  );
  const mut = useLogSourceMutations(workspaceId);

  const [enabled, setEnabled] = useState(true);
  const [dailyLimit, setDailyLimit] = useState('100000');
  const [retentionDays, setRetentionDays] = useState('30');
  const [revealedKey, setRevealedKey] = useState('');

  useEffect(() => {
    if (!srcQ.data) return;
    setEnabled(srcQ.data.source.enabled);
    setDailyLimit(String(srcQ.data.source.dailyLimit));
    setRetentionDays(String(srcQ.data.source.retentionDays));
    if (srcQ.data.ingestKey) setRevealedKey(srcQ.data.ingestKey);
  }, [srcQ.data]);

  const origin = typeof window !== 'undefined' ? window.location.origin : 'http://127.0.0.1:8080';
  const keySample = revealedKey || '<YOUR_LOG_INGEST_KEY>';
  const curlSnippet = `curl -X POST "${origin}/api/v1/ingest/logs" \\
  -H "Content-Type: application/json" \\
  -H "X-SoloMast-Log-Key: ${keySample}" \\
  -d '{"entries":[{"level":"error","service":"api","environment":"production","traceId":"trc_01","message":"upstream timeout","attrs":{"latencyMs":420}}]}'`;

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="结构化日志上报源配置"
      subtitle="服务端自动脱敏 Bearer Token、数据库 DSN、API Key 与敏感字段后再入库"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            关闭
          </Button>
          <Button
            disabled={!effectiveProjectId || !srcQ.data || mut.updateSourceMut.isPending}
            onClick={() =>
              mut.updateSourceMut.mutate(
                {
                  projectId: effectiveProjectId,
                  body: {
                    enabled,
                    dailyLimit: Math.max(100, Number.parseInt(dailyLimit, 10) || 100000),
                    retentionDays: Math.min(
                      365,
                      Math.max(1, Number.parseInt(retentionDays, 10) || 30),
                    ),
                  },
                },
                {
                  onSuccess: () => {
                    showToast('日志上报源配置已保存');
                    onClose();
                  },
                  onError: (err) => showToast(err.message),
                },
              )
            }
          >
            保存配置
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="flex flex-col gap-1.5">
          <span className="block text-[12px] font-medium text-[var(--sm-text)]">选择项目</span>
          <PopoverSelect
            ariaLabel="日志来源项目"
            fullWidth
            value={effectiveProjectId}
            options={
              projects.length > 0
                ? projects.map((p) => ({ id: p.id, label: p.name }))
                : [{ id: '', label: '请先创建项目' }]
            }
            onChange={(next) => {
              setRevealedKey('');
              setProjectId(next);
            }}
          />
        </div>

        <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3 text-[12.5px]">
          <div className="flex items-center justify-between gap-2">
            <span className="font-medium text-[var(--sm-text)]">
              当前密钥前缀：{srcQ.data?.source.ingestKeyPrefix ?? '初始化中…'}
            </span>
            <Button
              size="sm"
              variant="secondary"
              disabled={!effectiveProjectId || mut.rotateKeyMut.isPending}
              onClick={() =>
                mut.rotateKeyMut.mutate(effectiveProjectId, {
                  onSuccess: (res) => {
                    if (res.ingestKey) setRevealedKey(res.ingestKey);
                    showToast('已轮换日志上报密钥，旧密钥立即失效');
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
          <span>允许接收该项目日志批次上报</span>
          <span className="font-semibold">{enabled ? '已开启' : '已暂停'}</span>
        </button>

        <div className="grid gap-3 sm:grid-cols-2">
          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="log-daily-limit"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              每日配额上限
            </label>
            <input
              id="log-daily-limit"
              className={LOG_INPUT_CLS}
              value={dailyLimit}
              onChange={(e) => setDailyLimit(e.target.value)}
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="log-retention-days"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              保留天数（1–365）
            </label>
            <input
              id="log-retention-days"
              className={LOG_INPUT_CLS}
              value={retentionDays}
              onChange={(e) => setRetentionDays(e.target.value)}
            />
          </div>
        </div>

        <div className="space-y-1">
          <div className="flex items-center justify-between">
            <span className="text-[12px] font-medium text-[var(--sm-text)]">
              批量上报示例（最多 100 条/批）
            </span>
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
