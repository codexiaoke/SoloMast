import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { useWorkspace } from '../../../../core/workspace-context';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { ListRowsSkeleton } from '../../../../shared/components/ui/skeleton';
import { EmptyState } from '../../../../shared/components/ui/surface-card';
import { type Draft, scopeKey, scopes } from './catalog';
import { ConfigList } from './config-list';
import { Editor } from './editor';
import { Readers } from './readers';
import { Reviews } from './reviews';
import { ProjectDirectory, Toolbar, type View } from './toolbar';
import { message, useIndex } from './use-configuration';

interface Props {
  projectId: string;
  selected: string;
}

export function ConfigurationPage(props: Props) {
  const { workspace, user } = useWorkspace();
  return <Center key={JSON.stringify([workspace.id, user?.id, props.projectId])} {...props} />;
}

function Center({ projectId, selected }: Props) {
  const navigate = useNavigate();
  const directory = useIndex('');
  const project = useIndex(projectId);
  const [view, setView] = useState<View>(projectId ? 'app' : 'platform');
  const [draft, setDraft] = useState<Draft>();
  const data = project.data;
  const options = scopes(projectId, data?.targets ?? []);
  const scope = options.find((x) => scopeKey(x) === selected);
  function select(id: string, key = 'project') {
    void navigate({
      to: '/settings',
      search: {
        tab: 'configs',
        projectId: id || undefined,
        configScope: key === 'project' ? undefined : key,
      },
    });
  }
  const error = project.error || directory.error;
  if (error || !data || !directory.data || !scope)
    return (
      <PageShell title="配置中心">
        {error || (data && !scope) ? (
          <EmptyState
            title={error ? '无法打开配置中心' : '服务或环境已变更'}
            description={message(error) || '请重新选择配置范围。'}
            action={
              <Button onClick={() => (projectId ? select('') : void directory.refetch())}>
                {projectId ? '返回工作空间' : '重试'}
              </Button>
            }
          />
        ) : (
          <ListRowsSkeleton rows={5} />
        )}
      </PageShell>
    );
  return (
    <PageShell title="配置中心">
      <Toolbar
        projects={directory.data.projects}
        data={data}
        view={view}
        setView={setView}
        scope={scope}
        options={options}
        select={select}
      />
      {view === 'readers' ? (
        <Readers key={selected} data={data} scope={scope} select={select} />
      ) : view === 'reviews' ? (
        <Reviews data={data} open={setDraft} />
      ) : (
        <ConfigList
          key={view + selected}
          data={data}
          scope={scope}
          platform={view === 'platform'}
          open={setDraft}
        />
      )}
      {!projectId && <ProjectDirectory projects={data.projects} select={select} />}
      {draft && <Editor data={data} draft={draft} close={() => setDraft(undefined)} />}
    </PageShell>
  );
}
