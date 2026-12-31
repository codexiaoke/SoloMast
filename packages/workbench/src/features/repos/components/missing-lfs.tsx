import type { GitMissingLfs } from '@solomast/api-client';
import { bytes } from './common';

export function MissingLfs({ items }: { items: GitMissingLfs[] }) {
  if (!items.length) return null;
  return (
    <div className="repo-well space-y-2 text-[var(--sm-tint-amber-fg)]">
      <h3 className="font-medium">缺少 LFS 对象 · {items.length}</h3>
      <p>请从持有完整文件的本地副本向源仓库推送缺失对象，再重新检查或同步。</p>
      <div className="max-h-64 overflow-auto">
        {items.map((item) => (
          <div
            key={JSON.stringify([item.commitOid, item.path, item.oid])}
            className="sm-mono repo-row break-all text-xs"
          >
            {item.path} · {bytes(item.size)} · {item.commitOid.slice(0, 8)}
            <div>OID {item.oid}</div>
          </div>
        ))}
      </div>
    </div>
  );
}
