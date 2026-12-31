import type { AppRevision, AppSource, AppStoreIndex } from '@solomast/api-client';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { EmptyState } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { releases } from './market';
import { type Draft, kindName, message, muted, useStoreChange } from './store';

export type SourceDraft = {
  action: 'add' | 'template' | 'import' | 'export' | 'forget';
  source?: AppSource;
  catalog?: string;
};
export function copyCatalog({ release, compose }: Pick<AppRevision, 'release' | 'compose'>) {
  // Preserve field definitions but never export the instance's resolved parameters.
  const keys = new Set(Array.from(compose.matchAll(/\$\{([\w]+)(?::-[^}]+)?\}/g), (m) => m[1]));
  const parameters = release.parameters.filter((p) => keys.has(p.key));
  return JSON.stringify({ releases: [{ ...release, compose, parameters }] }, null, 2);
}
export function Sources({
  data,
  local,
  open,
  edit,
}: {
  data: AppStoreIndex;
  local: boolean;
  open: (draft: Draft) => void;
  edit: (d: SourceDraft) => void;
}) {
  const sync = useStoreChange();
  const toast = useToastStore((s) => s.show);
  const sources = data.sources.filter((s) => (s.kind === 'local') === local);
  if (!sources.length)
    return (
      <EmptyState
        title="还没有本地模板"
        description="粘贴 Compose 或导入目录文件，将单个应用或多个服务保存成可重复使用的模板。"
        action={
          <Button variant="secondary" onClick={() => edit({ action: 'template' })}>
            新建模板
          </Button>
        }
      />
    );
  return (
    <div className="divide-y divide-[var(--sm-hairline)]">
      {sources.map((s) => (
        <article key={s.id} className="flex flex-wrap items-center gap-3 py-4">
          <div className="min-w-0 flex-1 basis-56">
            <div className="flex flex-wrap items-center gap-2 text-[14px] font-semibold">
              <span className="break-all">{s.name}</span>
              <Badge>{kindName[s.kind]}</Badge>
            </div>
            <p className={muted}>
              {releases(s).length} 个应用 · {s.releases.length} 个版本{' '}
              {s.updatedAt && ` · ${new Date(s.updatedAt).toLocaleString()}`}
            </p>
            {s.url && <p className={`${muted} break-all`}>{s.url}</p>}
            {sync.variables?.id === s.id && sync.error && <p role="alert">{message(sync.error)}</p>}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {local &&
              releases(s).map((r) => (
                <Button
                  key={r.app}
                  variant="secondary"
                  size="sm"
                  onClick={() => open({ source: s, release: r })}
                >
                  安装 {r.name}
                </Button>
              ))}
            {s.url && (
              <Button
                size="sm"
                disabled={sync.isPending}
                variant="secondary"
                onClick={() =>
                  sync.mutate(
                    { action: 'sync', id: s.id, generation: s.revision },
                    { onSuccess: () => toast('目录已同步') },
                  )
                }
              >
                {sync.isPending && sync.variables.id === s.id ? '同步中…' : '同步目录'}
              </Button>
            )}
            <Button size="sm" variant="ghost" onClick={() => edit({ action: 'export', source: s })}>
              查看与导出
            </Button>
            {s.kind !== 'official' && (
              <Button
                variant="ghost"
                size="sm"
                onClick={() => edit({ action: 'forget', source: s })}
              >
                移除
              </Button>
            )}
          </div>
        </article>
      ))}
    </div>
  );
}
