import type { ImportCandidateRecord } from '../../../../../core/platform-store';
import {
  AlertIcon,
  BranchIcon,
  CheckCircleIcon,
} from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';

export interface CandidateDedupeSectionProps {
  candidates: readonly ImportCandidateRecord[];
  onConfirmImport: (candidateId: string, name: string) => void;
  onOpenExisting: (projectId: string) => void;
}

/** Displays discovered local directories, Git repos, and running containers with duplicate warnings. */
export function CandidateDedupeSection({
  candidates,
  onConfirmImport,
  onOpenExisting,
}: CandidateDedupeSectionProps) {
  return (
    <SurfaceCard className="space-y-4">
      <SectionHeader
        title="自动扫描发现的老项目（含重复识别）"
        subtitle="支持从本机目录、Git 仓库或运行中容器接回，识别到同一仓库时必须确认后再合并"
        badge={<Badge tone="accent">{candidates.length} 项待核对</Badge>}
      />

      <div className="space-y-3">
        {candidates.map((item) => (
          <div
            key={item.id}
            className="flex flex-col gap-3 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-3.5"
          >
            <div className="flex flex-wrap items-start justify-between gap-2">
              <div className="min-w-0 space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <Badge tone="neutral">{item.sourceKind}</Badge>
                  <h3 className="text-[14px] font-semibold text-[var(--sm-text)]">{item.name}</h3>
                  {item.imported ? (
                    <Badge tone="ok">
                      <CheckCircleIcon size={11} />
                      已处理
                    </Badge>
                  ) : item.duplicateOfProjectId ? (
                    <Badge tone="warn">疑似重复项目</Badge>
                  ) : (
                    <Badge tone="accent">可新建接入</Badge>
                  )}
                </div>
                <div className="flex flex-wrap items-center gap-2 text-[11.5px] text-[var(--sm-text-muted)]">
                  <span className="sm-mono break-all">{item.location}</span>
                  <PropPill icon={<BranchIcon size={11} />} mono>
                    {item.branch}
                  </PropPill>
                </div>
              </div>

              <div className="flex shrink-0 items-center gap-2">
                {item.duplicateOfProjectId ? (
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => onOpenExisting(item.duplicateOfProjectId ?? '')}
                  >
                    对比原项目
                  </Button>
                ) : null}
                <Button
                  variant={item.duplicateOfProjectId ? 'secondary' : 'primary'}
                  size="sm"
                  disabled={item.imported}
                  onClick={() => onConfirmImport(item.id, item.name)}
                >
                  {item.imported
                    ? '已接回'
                    : item.duplicateOfProjectId
                      ? '确认合并路径'
                      : '接回为新项目'}
                </Button>
              </div>
            </div>

            {item.duplicateReason ? (
              <div className="flex items-start gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-tint-amber-border)] bg-[var(--sm-tint-amber-bg)] px-3 py-2 text-[11.5px] text-[var(--sm-tint-amber-fg)]">
                <AlertIcon size={13} className="mt-0.5 shrink-0" />
                <span>{item.duplicateReason}</span>
              </div>
            ) : null}
          </div>
        ))}
      </div>
    </SurfaceCard>
  );
}
