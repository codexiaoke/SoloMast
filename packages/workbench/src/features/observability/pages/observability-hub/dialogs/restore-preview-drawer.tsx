import type { WorkspaceBackupRestorePreviewResponse } from '@solomast/api-client';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Drawer } from '../../../../../shared/components/ui/dialog-shells';
import { BACKUP_SECTION_LABELS } from '../../../api/use-backups';

/** Non-destructive restore dry-run drawer showing SHA-256 status, live vs archive counts, and safety warnings. */
export function RestorePreviewDrawer({
  preview,
  onClose,
}: {
  preview: WorkspaceBackupRestorePreviewResponse | null;
  onClose: () => void;
}) {
  return (
    <Drawer
      open={Boolean(preview)}
      onClose={onClose}
      title="恢复预演与差异核对"
      subtitle="只读干跑分析，不会修改或覆盖当前线上数据"
    >
      {preview ? (
        <div className="space-y-4 text-[13px]">
          <div className="flex flex-wrap items-center gap-2">
            <Badge tone={preview.integrityOk ? 'ok' : 'error'}>
              {preview.integrityOk ? 'SHA-256 归档校验通过' : '归档完整性异常'}
            </Badge>
            <Badge tone="neutral">
              {preview.scope === 'project' ? '单项目范围' : '全空间范围'}
            </Badge>
            {preview.redacted ? <Badge tone="accent">脱敏快照</Badge> : null}
          </div>

          <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3 font-mono text-[11.5px] text-[var(--sm-text-muted)]">
            SHA-256: {preview.archiveSha256}
          </div>

          {preview.warnings.length > 0 ? (
            <div className="space-y-1.5 rounded-[var(--sm-radius-md)] border border-[var(--sm-tint-amber-border)] bg-[var(--sm-bg-well)] p-3 text-[12px] text-[var(--sm-text)]">
              <div className="font-semibold">恢复前安全提示</div>
              <ul className="list-disc space-y-1 pl-4 text-[var(--sm-text-muted)]">
                {preview.warnings.map((w) => (
                  <li key={w}>{w}</li>
                ))}
              </ul>
            </div>
          ) : null}

          <div className="overflow-x-auto border-y border-[var(--sm-hairline)]">
            <table className="w-full border-collapse text-left text-[12.5px]">
              <thead>
                <tr className="border-b border-[var(--sm-hairline)] text-[11.5px] text-[var(--sm-text-muted)]">
                  <th className="py-1.5 pr-3 font-medium">数据分片</th>
                  <th className="px-3 py-1.5 font-medium text-right">归档记录</th>
                  <th className="py-1.5 pl-3 font-medium text-right">线上当前</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--sm-hairline)]">
                {preview.sections.map((s) => (
                  <tr key={s.section}>
                    <td className="py-2 pr-3 font-medium text-[var(--sm-text)]">
                      {BACKUP_SECTION_LABELS[s.section] ?? s.section}
                    </td>
                    <td className="px-3 py-2 text-right font-mono">{s.archiveCount}</td>
                    <td className="py-2 pl-3 text-right font-mono text-[var(--sm-text-muted)]">
                      {s.liveCount}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      ) : null}
    </Drawer>
  );
}
