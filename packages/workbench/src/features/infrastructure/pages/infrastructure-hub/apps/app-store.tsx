import { useState } from 'react';
import { useWorkspace } from '../../../../../core/workspace-context';
import { PlusIcon } from '../../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../../shared/components/layout/page-shell';
import { Button } from '../../../../../shared/components/ui/button';
import { EmptyState, SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { GitServiceCard } from '../sections/git-service-card';
import { DeployDialog } from './deploy-dialog';
import { Instances } from './instances';
import { Market } from './market';
import { SourceDialog } from './source-dialog';
import { copyCatalog, type SourceDraft, Sources } from './sources';
import { type Draft, message, muted, useStoreIndex, versionsFor } from './store';

type Tab = 'market' | 'installed' | 'updates' | 'templates' | 'sources';
export function AppStore() {
  const { workspace, user } = useWorkspace();
  if (user?.role !== 'super_admin')
    return (
      <PageShell title="应用商店">
        <GitServiceCard />
      </PageShell>
    );
  return <StorePage key={workspace.id} />;
}
function StorePage() {
  const query = useStoreIndex();
  const [tab, setTab] = useState<Tab>('market');
  const [draft, setDraft] = useState<Draft>();
  const [source, setSource] = useState<SourceDraft>();
  const data = query.data;
  const updates = data?.instances.filter((i) => versionsFor(data.sources, i).update).length;
  const tabs = [
    { id: 'market', label: '应用市场' },
    { id: 'installed', label: '已安装' },
    { id: 'updates', label: '可用更新', count: updates || undefined },
    { id: 'templates', label: '我的模板' },
    { id: 'sources', label: '应用源' },
  ] as const;
  return (
    <PageShell
      title="应用商店"
      actions={
        data && (
          <Button
            variant="secondary"
            onClick={() => setSource({ action: tab === 'sources' ? 'add' : 'template' })}
          >
            <PlusIcon size={14} />
            {tab === 'sources' ? '添加应用源' : '导入模板'}
          </Button>
        )
      }
    >
      {query.isLoading && <p className={muted}>正在加载应用目录…</p>}
      {query.error && (
        <EmptyState
          title="无法加载应用目录"
          description={message(query.error)}
          action={
            <Button variant="secondary" onClick={() => void query.refetch()}>
              重试
            </Button>
          }
        />
      )}
      {data && (
        <>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <SegmentedControl<Tab>
              value={tab}
              onChange={setTab}
              ariaLabel="应用商店"
              options={tabs}
            />
            <Button
              size="sm"
              variant="ghost"
              className="hidden sm:inline-flex"
              disabled={query.isFetching}
              onClick={() => void query.refetch()}
            >
              {query.isFetching ? '刷新中…' : '刷新'}
            </Button>
          </div>
          {tab === 'market' && (
            <Market data={data} open={setDraft} git={() => setTab('installed')} />
          )}
          {(tab === 'installed' || tab === 'updates') && (
            <Instances
              key={tab}
              data={data}
              updates={tab === 'updates'}
              open={setDraft}
              save={(item) => setSource({ action: 'import', catalog: copyCatalog(item.current) })}
            />
          )}
          {(tab === 'sources' || tab === 'templates') && (
            <Sources data={data} local={tab === 'templates'} open={setDraft} edit={setSource} />
          )}
          {source && (
            <SourceDialog
              draft={source}
              close={() => setSource(undefined)}
              saved={(local) => {
                setSource(undefined);
                setTab(local ? 'templates' : 'sources');
              }}
            />
          )}
          {draft && (
            <DeployDialog
              data={data}
              draft={draft}
              close={() => setDraft(undefined)}
              done={() => {
                setDraft(undefined);
                setTab('installed');
              }}
            />
          )}
        </>
      )}
      {!data && !query.isLoading && <GitServiceCard />}
    </PageShell>
  );
}
