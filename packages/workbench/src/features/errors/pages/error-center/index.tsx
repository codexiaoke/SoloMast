import type { ErrorIssueStatus, ErrorLevel } from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useEffect, useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { SplitWorkbench } from '../../../../shared/components/layout/page-shell';
import { Drawer } from '../../../../shared/components/ui/dialog-shells';
import {
  useConvertErrorToTask,
  useDeleteErrorIssue,
  useErrorIssues,
  useErrorProjects,
  useErrorSources,
  useRotateErrorSourceKey,
  useSendTestErrorEvent,
  useUpdateErrorIssue,
  useUpsertErrorSource,
} from '../../api/use-errors';
import { ErrorSourceDialog } from './dialogs/source-dialog';
import { ErrorSubbar } from './sections/error-subbar';
import { ErrorIssueDetail } from './sections/issue-detail';
import { ErrorIssueList } from './sections/issue-list';

export interface ErrorCenterPageProps {
  initialIssueId?: string;
}

/** Application error tracking master-detail workbench mounted at /errors. */
export function ErrorCenterPage({ initialIssueId }: ErrorCenterPageProps) {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();

  const [projectId, setProjectId] = useState('');
  const [status, setStatus] = useState('');
  const [level, setLevel] = useState('');
  const [query, setQuery] = useState('');
  const [includeTest, setIncludeTest] = useState(false);
  const [selectedId, setSelectedId] = useState(initialIssueId ?? '');
  const [mobileDetailOpen, setMobileDetailOpen] = useState(false);
  const [sourceOpen, setSourceOpen] = useState(false);
  const [revealedKey, setRevealedKey] = useState('');

  useEffect(() => {
    if (initialIssueId) setSelectedId(initialIssueId);
  }, [initialIssueId]);

  const projectsQuery = useErrorProjects(workspace.id);
  const sourcesQuery = useErrorSources(workspace.id);
  const issuesQuery = useErrorIssues(workspace.id, {
    projectId: projectId || undefined,
    status: (status || undefined) as ErrorIssueStatus | undefined,
    level: (level || undefined) as ErrorLevel | undefined,
    includeTest,
    q: query,
  });

  const upsertSource = useUpsertErrorSource(workspace.id);
  const rotateKey = useRotateErrorSourceKey(workspace.id);
  const sendTest = useSendTestErrorEvent(workspace.id);
  const updateIssue = useUpdateErrorIssue(workspace.id);
  const convertTask = useConvertErrorToTask(workspace.id);
  const deleteIssue = useDeleteErrorIssue(workspace.id);

  const projects = projectsQuery.data?.items ?? [];
  const sources = sourcesQuery.data?.items ?? [];
  const items = issuesQuery.data?.items ?? [];
  const activeId = items.some((i) => i.id === selectedId) ? selectedId : (items[0]?.id ?? '');

  const renderDetail = () => (
    <ErrorIssueDetail
      workspaceId={workspace.id}
      issueId={activeId}
      saving={updateIssue.isPending}
      converting={convertTask.isPending}
      deleting={deleteIssue.isPending}
      onUpdate={(id, body) => updateIssue.mutate({ issueId: id, body })}
      onConvertTask={(id) => convertTask.mutate({ issueId: id, body: { priority: 'high' } })}
      onDelete={(id) =>
        deleteIssue.mutate(id, {
          onSuccess: () => {
            setSelectedId('');
            setMobileDetailOpen(false);
          },
        })
      }
      onOpenProjectTasks={(prjId) => void navigate({ to: `/projects/${prjId}/tasks` })}
    />
  );

  return (
    <>
      <SplitWorkbench
        subbar={
          <ErrorSubbar
            stats={issuesQuery.data?.stats}
            projects={projects}
            projectId={projectId}
            status={status}
            level={level}
            query={query}
            includeTest={includeTest}
            onProjectChange={setProjectId}
            onStatusChange={setStatus}
            onLevelChange={setLevel}
            onQueryChange={setQuery}
            onIncludeTestChange={setIncludeTest}
            onOpenSources={() => {
              setRevealedKey('');
              setSourceOpen(true);
            }}
          />
        }
        master={
          <ErrorIssueList
            items={items}
            loading={issuesQuery.isLoading}
            selectedId={activeId}
            onSelect={(id) => {
              setSelectedId(id);
              if (window.innerWidth < 768) setMobileDetailOpen(true);
            }}
          />
        }
        detail={renderDetail()}
      />

      <Drawer open={mobileDetailOpen} onClose={() => setMobileDetailOpen(false)} title="异常详情">
        <div className="-mx-4 -my-4">{renderDetail()}</div>
      </Drawer>

      {sourceOpen ? (
        <ErrorSourceDialog
          open
          projects={projects}
          sources={sources}
          initialProjectId={projectId || projects[0]?.id}
          saving={upsertSource.isPending}
          rotating={rotateKey.isPending}
          sendingTest={sendTest.isPending}
          revealedKey={revealedKey}
          onClose={() => setSourceOpen(false)}
          onSave={(prjId, body) =>
            upsertSource.mutate(
              { projectId: prjId, body },
              { onSuccess: (res) => res.ingestKey && setRevealedKey(res.ingestKey) },
            )
          }
          onRotateKey={(prjId) =>
            rotateKey.mutate(prjId, {
              onSuccess: (res) => res.ingestKey && setRevealedKey(res.ingestKey),
            })
          }
          onSendTest={(prjId) => sendTest.mutate(prjId, { onSuccess: () => setIncludeTest(true) })}
        />
      ) : null}
    </>
  );
}
