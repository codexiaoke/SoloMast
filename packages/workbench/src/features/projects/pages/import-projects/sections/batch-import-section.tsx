import type {
  CommitProjectImportItem,
  ImportCandidateInput,
  ImportCandidatePreview,
  ProjectSourceKind,
} from '@solomast/api-client';
import { useState } from 'react';

import { useDesktopBridge } from '../../../../../core/desktop-context';
import { AlertIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';

const SOURCE_KIND_OPTIONS: readonly { id: ProjectSourceKind; label: string }[] = [
  { id: 'git_repo', label: 'Git 仓库地址' },
  { id: 'local_dir', label: '本机代码目录' },
  { id: 'service', label: '已部署服务' },
];

export interface BatchImportSectionProps {
  previews: readonly ImportCandidatePreview[];
  previewing: boolean;
  committing: boolean;
  onPreview: (candidates: ImportCandidateInput[]) => void;
  onCommit: (items: CommitProjectImportItem[]) => void;
  onOpenExisting: (projectId: string) => void;
  onResetPreview: () => void;
}

/** Real batch import wizard with server-side normalized URL/path deduplication and merge confirmation. */
export function BatchImportSection({
  previews,
  previewing,
  committing,
  onPreview,
  onCommit,
  onOpenExisting,
  onResetPreview,
}: BatchImportSectionProps) {
  const desktop = useDesktopBridge();
  const showToast = useToastStore((s) => s.show);
  const [kind, setKind] = useState<ProjectSourceKind>('git_repo');
  const [deviceLabel, setDeviceLabel] = useState('');
  const [rawLines, setRawLines] = useState('');
  const [scanning, setScanning] = useState(false);
  const [actionsByIndex, setActionsByIndex] = useState<Record<number, 'create' | 'merge' | 'skip'>>(
    {},
  );

  const handleDesktopScan = async () => {
    if (!desktop) return;
    setScanning(true);
    try {
      const scanned = await desktop.workspace.scanDirectory();
      if (scanned.canceled) return;
      if (scanned.projects.length === 0) {
        showToast('未在所选目录发现 Git 仓库或代码项目');
        return;
      }
      setKind('local_dir');
      setRawLines(scanned.projects.map((item) => item.directoryPath).join('\n'));
      showToast(`已扫描到 ${scanned.projects.length} 个本地项目，可点击「预演检测重复」`);
    } catch (err) {
      showToast(err instanceof Error ? err.message : '扫描目录失败');
    } finally {
      setScanning(false);
    }
  };

  const handleAnalyze = (event: React.FormEvent) => {
    event.preventDefault();
    const lines = rawLines
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter(Boolean);
    if (lines.length === 0) return;

    setActionsByIndex({});
    onPreview(
      lines.map((locator) => ({
        kind,
        locator,
        deviceLabel: deviceLabel.trim() || undefined,
      })),
    );
  };

  const resolveAction = (item: ImportCandidatePreview): 'create' | 'merge' | 'skip' => {
    return actionsByIndex[item.index] ?? item.suggestedAction;
  };

  const handleCommitAll = () => {
    const payload: CommitProjectImportItem[] = previews.map((item) => {
      const action = resolveAction(item);
      return {
        action,
        kind: item.kind,
        name: item.suggestedName,
        locator: item.locator,
        branch: item.branch || undefined,
        deviceLabel: item.deviceLabel || undefined,
        summary: item.summary || undefined,
        targetProjectId: action === 'merge' ? (item.duplicateOfProjectId ?? null) : null,
      };
    });
    onCommit(payload);
    setRawLines('');
    setActionsByIndex({});
  };

  return (
    <SurfaceCard className="space-y-4">
      <SectionHeader
        title="批量接入已有项目（自动去重合并）"
        subtitle="粘贴多个 Git 地址或本机目录（每行一条），系统自动比对已有仓库与目录，确认后再新建或合并"
      />

      <form onSubmit={handleAnalyze} className="space-y-3">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-[180px_minmax(0,1fr)]">
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">来源类型</span>
            <PopoverSelect
              ariaLabel="选择批量导入来源类型"
              value={kind}
              options={SOURCE_KIND_OPTIONS}
              onChange={(next) => setKind(next as ProjectSourceKind)}
              fullWidth
            />
          </div>
          <div className="space-y-1.5">
            <label
              htmlFor="import-device-label"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              设备备注（可选）
            </label>
            <input
              id="import-device-label"
              type="text"
              value={deviceLabel}
              onChange={(event) => setDeviceLabel(event.target.value)}
              placeholder="例如：MacBook Pro / 办公室台式机"
              className="h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
            />
          </div>
        </div>

        <div className="space-y-1.5">
          <div className="flex items-center justify-between gap-2">
            <label
              htmlFor="import-lines"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              候选地址列表（每行一条）
            </label>
            {desktop ? (
              <Button
                type="button"
                size="sm"
                variant="ghost"
                disabled={scanning}
                onClick={() => void handleDesktopScan()}
              >
                {scanning ? '正在扫描…' : '选择并扫描本机文件夹'}
              </Button>
            ) : null}
          </div>
          <textarea
            id="import-lines"
            rows={4}
            value={rawLines}
            onChange={(event) => setRawLines(event.target.value)}
            placeholder={
              kind === 'git_repo'
                ? 'git@github.com:xiaoke/clipnote.git\nhttps://github.com/xiaoke/new-cli-tool'
                : '~/code/projects/clipnote\n~/code/projects/billing-worker'
            }
            className="sm-mono w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12.5px] leading-[1.6] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
          />
        </div>

        <div className="flex justify-end">
          <Button variant="secondary" type="submit" disabled={!rawLines.trim() || previewing}>
            {previewing ? '正在检测重复…' : '预演检测重复'}
          </Button>
        </div>
      </form>

      {previews.length > 0 ? (
        <div className="space-y-3 border-t border-[var(--sm-hairline)] pt-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-[13px] font-semibold text-[var(--sm-text)]">
              检测结果（{previews.length} 项）
            </span>
            <div className="flex items-center gap-2">
              <Button variant="ghost" size="sm" onClick={onResetPreview}>
                清空预演
              </Button>
              <Button variant="primary" size="sm" disabled={committing} onClick={handleCommitAll}>
                {committing ? '正在写入…' : '确认执行导入'}
              </Button>
            </div>
          </div>

          <div className="divide-y divide-[var(--sm-hairline)] rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)]">
            {previews.map((item) => {
              const currentAction = resolveAction(item);
              const actionOptions = item.duplicateOfProjectId
                ? [
                    {
                      id: 'merge',
                      label: `合并到「${item.duplicateOfProjectName ?? '原项目'}」`,
                    },
                    { id: 'create', label: '仍新建独立项目' },
                    { id: 'skip', label: '跳过此项' },
                  ]
                : [
                    { id: 'create', label: '新建项目' },
                    { id: 'skip', label: '跳过此项' },
                  ];

              return (
                <div key={item.index} className="space-y-2 px-4 py-3">
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="min-w-0 space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-[13.5px] font-semibold text-[var(--sm-text)]">
                          {item.suggestedName}
                        </span>
                        <Badge tone={item.duplicateOfProjectId ? 'warn' : 'ok'}>
                          {item.duplicateOfProjectId ? '检测到重复' : '新项目'}
                        </Badge>
                      </div>
                      <p className="sm-mono break-all text-[11.5px] text-[var(--sm-text-muted)]">
                        {item.locator}
                      </p>
                    </div>

                    <div className="flex shrink-0 flex-wrap items-center gap-2">
                      {item.duplicateOfProjectId ? (
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => onOpenExisting(item.duplicateOfProjectId ?? '')}
                        >
                          查看原项目
                        </Button>
                      ) : null}
                      <PopoverSelect
                        ariaLabel={`选择「${item.suggestedName}」处理方式`}
                        compact
                        align="right"
                        value={currentAction}
                        options={actionOptions}
                        onChange={(next) =>
                          setActionsByIndex((prev) => ({
                            ...prev,
                            [item.index]: next as 'create' | 'merge' | 'skip',
                          }))
                        }
                      />
                    </div>
                  </div>

                  {item.duplicateReason ? (
                    <p className="flex items-center gap-1.5 text-[11.5px] text-[var(--sm-tint-amber-fg)]">
                      <AlertIcon size={12} className="shrink-0" />
                      <span>
                        与已有项目「{item.duplicateOfProjectName}」匹配，建议直接合并关联来源。
                      </span>
                    </p>
                  ) : null}
                </div>
              );
            })}
          </div>
        </div>
      ) : null}
    </SurfaceCard>
  );
}
