import { type AppInstance, changeAppStore } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { useApiClient } from '../../../../../core/api-context';
import { useWorkspace } from '../../../../../core/workspace-context';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { Difference } from './compose-editor';
import { type Draft, message, muted, useStoreChange } from './store';
import { SaveSecret } from './vault';

export function History({
  item,
  draft,
  open,
}: {
  item: AppInstance;
  draft: Draft;
  open: (d: Draft) => void;
}) {
  const { workspace } = useWorkspace();
  const client = useApiClient();
  const body = { action: 'history' as const, id: item.id, generation: item.generation };
  const query = useQuery({
    queryKey: [workspace.id, 'apps', 'history', item.id, item.generation],
    queryFn: ({ signal }) =>
      changeAppStore({ client, signal, path: { workspaceId: workspace.id }, body }),
    retry: false,
    gcTime: 0,
  });
  const [selected, setSelected] = useState('');
  if (query.error) return <p role="alert">{message(query.error)}</p>;
  const rows = query.data?.history;
  if (!rows?.length) return <p className={muted}>正在读取配置历史…</p>;
  const rev = rows.find((r) => String(r.revision) === selected) ?? rows[0];
  if (!rev) return null;
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <PopoverSelect
          ariaLabel="历史版本"
          value={String(rev.revision)}
          onChange={setSelected}
          options={rows.map((r) => ({
            id: String(r.revision),
            label: `#${r.revision} · ${r.release.version} · ${new Date(r.createdAt).toLocaleString()}`,
          }))}
        />
        <span className={muted}>{rev.author}</span>
        <Button
          variant="secondary"
          size="sm"
          disabled={item.locked && rev.release.version !== item.current.release.version}
          onClick={() =>
            open({ ...draft, release: rev.release, compose: rev.compose, params: rev.params })
          }
        >
          载入编辑器
        </Button>
      </div>
      <Difference title="该版本与源模板" before={rev.release.compose} after={rev.compose} />
      {rev.revision !== item.current.revision && (
        <Difference title="当前部署与所选配置" before={item.current.compose} after={rev.compose} />
      )}
      <p className={muted}>载入配置后可继续修改。部署沿用当前凭证，不恢复卷数据。</p>
    </div>
  );
}
export function Credentials({ item }: { item: AppInstance }) {
  const mutation = useStoreChange();
  const { data, reset } = mutation;
  // Hide revealed values when leaving the page or after a short reading window.
  useEffect(() => {
    if (!data?.secret) return;
    const timer = window.setTimeout(reset, 30000);
    window.addEventListener('blur', reset);
    return () => {
      clearTimeout(timer);
      window.removeEventListener('blur', reset);
    };
  }, [data, reset]);
  return (
    <div className="space-y-2">
      {item.current.release.parameters
        .filter((p) => p.type === 'secret')
        .map((p) => (
          <div className="flex flex-wrap items-center gap-3" key={p.key}>
            <span>{p.label}</span>
            {mutation.variables?.key === p.key && mutation.data?.secret ? (
              <>
                <code className="sm-mono select-all break-all">{mutation.data.secret}</code>
                <Button variant="secondary" size="sm" onClick={() => mutation.reset()}>
                  隐藏
                </Button>
              </>
            ) : (
              <Button
                variant="secondary"
                size="sm"
                disabled={mutation.isPending}
                onClick={() =>
                  mutation.mutate({
                    action: 'reveal',
                    id: item.id,
                    generation: item.generation,
                    key: p.key,
                  })
                }
              >
                查看
              </Button>
            )}
            <SaveSecret item={item} field={p.key} label={p.label} />
          </div>
        ))}
      {mutation.error && <p role="alert">{message(mutation.error)}</p>}
    </div>
  );
}
