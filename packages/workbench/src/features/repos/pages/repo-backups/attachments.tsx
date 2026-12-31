import { type GitBackup, listGitReleases, type SoloMastApiClient } from '@solomast/api-client';
import type { WorkspaceScope } from '../../api/reader';

// The restore endpoint checks every live registration, including drafts, against file IDs in the manifest.
export async function checkAttachments(
  client: SoloMastApiClient,
  path: WorkspaceScope,
  backup: GitBackup,
) {
  const files = new Map(backup.manifest?.attachments.map((file) => [file.relativePath, file]));
  const conflicts: string[] = [];
  let total = 0;
  for (let offset = 0; ; offset += 100) {
    const { items } = await listGitReleases({ client, path, query: { limit: 100, offset } });
    for (const release of items) {
      for (const file of release.attachments) {
        total++;
        const saved = files.get(file.id);
        if (!saved || saved.size !== file.sizeBytes || saved.sha256 !== file.sha256)
          conflicts.push(`${release.tagName} / ${file.filename}`);
      }
    }
    if (items.length < 100) return { total, conflicts };
  }
}

export function Attachments({
  backup,
  check,
}: {
  backup: GitBackup;
  check?: Awaited<ReturnType<typeof checkAttachments>>;
}) {
  return (
    <>
      {check && (
        <p role="status" className={check.conflicts.length ? 'repo-error' : 'repo-sub'}>
          已核对 {check.total} 个当前附件。
          {check.conflicts.length
            ? `以下附件缺失或内容不符，无法覆盖：${check.conflicts.join('、')}`
            : '未发现冲突。'}
        </p>
      )}
      <details className="repo-sub">
        <summary className="cursor-pointer">
          备份附件 · {backup.manifest?.attachments.length ?? 0} 个
        </summary>
        {backup.manifest?.attachments.map((a) => (
          <p key={a.relativePath} className="sm-mono break-all">
            {a.relativePath} · SHA-256 {a.sha256}
          </p>
        ))}
      </details>
    </>
  );
}
