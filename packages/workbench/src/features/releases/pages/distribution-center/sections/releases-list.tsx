import type { DistributionReleaseItem } from '@solomast/api-client';
import { useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { EmptyState } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { useDistributionMutations } from '../../../api/use-releases';

interface ReleasesListProps {
  workspaceId: string;
  appId: string;
  releases: DistributionReleaseItem[];
  onCreateRelease: () => void;
  onUploadFile: (rel: DistributionReleaseItem) => void;
}

const CHANNEL_FILTER = [
  { id: '', label: '全部渠道' },
  { id: 'stable', label: 'Stable' },
  { id: 'beta', label: 'Beta' },
  { id: 'alpha', label: 'Alpha' },
  { id: 'nightly', label: 'Nightly' },
];

const STATUS_META: Record<
  DistributionReleaseItem['status'],
  { label: string; tone: 'neutral' | 'ok' | 'warn' | 'error' }
> = {
  draft: { label: '草稿', tone: 'neutral' },
  published: { label: '已发布', tone: 'ok' },
  paused: { label: '已熔断暂停', tone: 'warn' },
  yanked: { label: '已撤回下架', tone: 'error' },
};

function formatBytes(n: number): string {
  if (n >= 1024 * 1024) return `${(n / (1024 * 1024)).toFixed(1)} MB`;
  if (n >= 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${n} B`;
}

/** Tabular release list with rollout, circuit-breaker controls, and attached platform binaries. */
export function ReleasesList({
  workspaceId,
  appId,
  releases,
  onCreateRelease,
  onUploadFile,
}: ReleasesListProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useDistributionMutations(workspaceId);
  const [channel, setChannel] = useState('');

  const rows = releases.filter((r) => !channel || r.channel === channel);

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <PopoverSelect
          ariaLabel="筛选发布渠道"
          value={channel}
          options={CHANNEL_FILTER}
          onChange={setChannel}
        />
        <span className="ml-auto text-[12px] text-[var(--sm-text-muted)]">
          共 {rows.length} 个版本
        </span>
      </div>

      {rows.length === 0 ? (
        <EmptyState
          title="尚未创建应用版本"
          description="创建版本草稿并上传 macOS / Windows / Linux 安装包，发布后即可通过公开页或自动更新接口分发。"
          action={
            <Button variant="secondary" onClick={onCreateRelease}>
              创建第一个版本
            </Button>
          }
        />
      ) : (
        <div className="divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]">
          {rows.map((rel) => {
            const st = STATUS_META[rel.status];
            return (
              <div key={rel.id} className="space-y-2.5 py-3.5 text-[13px]">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="sm-mono text-[14px] font-semibold text-[var(--sm-text)]">
                      {rel.version}
                    </span>
                    <Badge tone="accent">{rel.channel}</Badge>
                    <Badge tone={st.tone}>{st.label}</Badge>
                    <Badge tone="neutral">灰度 {rel.rolloutPercent}%</Badge>
                    {rel.mandatory ? <Badge tone="warn">强制更新</Badge> : null}
                  </div>

                  <div className="flex flex-wrap items-center gap-1.5">
                    {rel.status !== 'yanked' ? (
                      <Button size="sm" variant="secondary" onClick={() => onUploadFile(rel)}>
                        上传安装包
                      </Button>
                    ) : null}
                    {rel.status === 'draft' || rel.status === 'paused' ? (
                      <Button
                        size="sm"
                        onClick={() =>
                          mut.updateReleaseMut.mutate(
                            { appId, releaseId: rel.id, body: { status: 'published' } },
                            {
                              onSuccess: () => showToast(`版本 ${rel.version} 已正式发布`),
                              onError: (err) => showToast(err.message),
                            },
                          )
                        }
                      >
                        {rel.status === 'paused' ? '恢复发布' : '正式发布'}
                      </Button>
                    ) : null}
                    {rel.status === 'published' ? (
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() =>
                          mut.updateReleaseMut.mutate(
                            {
                              appId,
                              releaseId: rel.id,
                              body: { status: 'paused', pauseReason: '管理员手动暂停推荐' },
                            },
                            {
                              onSuccess: () => showToast(`已暂停版本 ${rel.version} 的更新推荐`),
                              onError: (err) => showToast(err.message),
                            },
                          )
                        }
                      >
                        熔断暂停
                      </Button>
                    ) : null}
                    {rel.status !== 'yanked' ? (
                      <Button
                        size="sm"
                        variant="ghost"
                        className="text-[var(--sm-danger-text)]"
                        onClick={() =>
                          mut.updateReleaseMut.mutate(
                            { appId, releaseId: rel.id, body: { status: 'yanked' } },
                            {
                              onSuccess: () => showToast(`已下架撤回版本 ${rel.version}`),
                              onError: (err) => showToast(err.message),
                            },
                          )
                        }
                      >
                        下架撤回
                      </Button>
                    ) : null}
                  </div>
                </div>

                {rel.pauseReason ? (
                  <div className="text-[12px] text-[var(--sm-tint-amber-fg)]">
                    暂停原因：{rel.pauseReason}
                  </div>
                ) : null}
                {rel.releaseNotes ? (
                  <p className="whitespace-pre-wrap text-[12.5px] text-[var(--sm-text-muted)]">
                    {rel.releaseNotes}
                  </p>
                ) : null}

                {rel.files.length > 0 ? (
                  <div className="divide-y divide-[var(--sm-hairline)] rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3">
                    {rel.files.map((f) => (
                      <div
                        key={f.id}
                        className="flex flex-wrap items-center justify-between gap-2 py-2 text-[12px]"
                      >
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="sm-mono font-medium text-[var(--sm-text)]">
                            {f.filename}
                          </span>
                          <Badge tone="neutral">
                            {f.platform}/{f.arch}
                          </Badge>
                          <span className="text-[var(--sm-text-muted)]">
                            {formatBytes(f.sizeBytes)} · 下载 {f.downloadCount} 次
                          </span>
                          <button
                            type="button"
                            onClick={() => {
                              void navigator.clipboard?.writeText(f.sha256);
                              showToast('SHA-256 校验值已复制');
                            }}
                            className="sm-mono cursor-pointer text-[11px] text-[var(--sm-accent-text)] hover:underline"
                          >
                            SHA256:{f.sha256.slice(0, 12)}…
                          </button>
                        </div>
                        <Button
                          size="sm"
                          variant="ghost"
                          className="text-[var(--sm-danger-text)]"
                          onClick={() =>
                            mut.deleteFileMut.mutate(
                              { appId, releaseId: rel.id, fileId: f.id },
                              {
                                onSuccess: () => showToast(`已删除 ${f.filename}`),
                                onError: (err) => showToast(err.message),
                              },
                            )
                          }
                        >
                          删除
                        </Button>
                      </div>
                    ))}
                  </div>
                ) : (
                  <div className="text-[12px] text-[var(--sm-text-muted)]">
                    尚未上传安装包文件，点击右上角「上传安装包」添加制品。
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
