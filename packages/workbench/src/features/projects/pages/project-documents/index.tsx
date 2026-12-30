import { useNavigate } from '@tanstack/react-router';
import { useCallback, useEffect, useState } from 'react';
import { useWorkspace } from '../../../../core/workspace-context';
import { MenuIcon } from '../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { Drawer } from '../../../../shared/components/ui/dialog-shells';
import { ListRowsSkeleton } from '../../../../shared/components/ui/skeleton';
import { EmptyState } from '../../../../shared/components/ui/surface-card';
import { useDocument, useDocuments } from '../../api/use-documents';
import { DocumentReader } from './document-reader';
import { DocumentTree } from './document-tree';
import { directory, type ReaderSearch } from './documents';

interface Props {
  projectId: string;
  search: ReaderSearch;
}

export function ProjectDocumentsPage({ projectId, search }: Props) {
  const { workspace } = useWorkspace();
  return (
    <Reader
      key={workspace.id + projectId}
      workspaceId={workspace.id}
      projectId={projectId}
      search={search}
    />
  );
}

function Reader({ projectId, workspaceId, search }: Props & { workspaceId: string }) {
  const [term, setTerm] = useState('');
  const [query, setQuery] = useState('');
  const [showTree, setShowTree] = useState(false);
  const navigate = useNavigate();
  // Query the latest bodies after a typing pause without clearing the open document.
  useEffect(() => {
    const timer = setTimeout(() => setQuery(term.trim()), 180);
    return () => clearTimeout(timer);
  }, [term]);
  const index = useDocuments(workspaceId, projectId);
  const matches = useDocuments(workspaceId, projectId, query);
  const items = index.data ?? [];
  const selected = search.doc ?? directory(items)[0]?.docs[0]?.id ?? '';
  const detail = useDocument(workspaceId, projectId, selected, search.version);
  // Pin the initial selection so a new entry sorting above it cannot interrupt reading.
  useEffect(() => {
    if (!search.doc && selected)
      void navigate({
        to: '/projects/$projectId/docs',
        params: { projectId },
        search: { ...search, doc: selected },
        replace: true,
      });
  }, [navigate, projectId, search, selected]);
  const open = useCallback(
    (next: ReaderSearch) => {
      setShowTree(false);
      void navigate({ to: '/projects/$projectId/docs', params: { projectId }, search: next });
    },
    [navigate, projectId],
  );
  const nav = (
    <DocumentTree
      term={term}
      onSearch={setTerm}
      items={matches.data ?? []}
      doc={detail.data}
      loading={matches.isLoading}
      onOpen={open}
    />
  );
  return (
    <PageShell
      title="文档与需求"
      maxWidthClass="max-w-[1380px]"
      actions={
        items.length > 0 ? (
          <Button className="md:hidden" variant="secondary" onClick={() => setShowTree(true)}>
            <MenuIcon size={14} />
            目录与搜索
          </Button>
        ) : null
      }
    >
      {index.isLoading ? (
        <ListRowsSkeleton rows={6} />
      ) : index.isError ? (
        <EmptyState
          title="无法读取文档目录"
          description="请检查网络和项目访问权限。"
          action={<Button onClick={() => void index.refetch()}>重试</Button>}
        />
      ) : !items.length ? (
        <EmptyState
          title="暂无项目文档"
          description="Agent 整理的需求、技术设计和从仓库同步的 Markdown 会显示在这里。"
        />
      ) : (
        <div className="grid min-w-0 gap-6 md:grid-cols-[212px_minmax(0,1fr)] lg:grid-cols-[240px_minmax(0,1fr)] lg:gap-8">
          <aside className="sticky top-3 hidden max-h-[calc(100dvh-132px)] min-w-0 self-start overflow-y-auto border-r border-[var(--sm-hairline)] pr-4 md:block">
            {nav}
          </aside>
          {showTree && (
            <Drawer
              open
              side="left"
              className="[--sm-drawer-w:320px]"
              title="目录与搜索"
              onClose={() => setShowTree(false)}
            >
              {nav}
            </Drawer>
          )}
          <div className="min-w-0">
            {matches.isError && <p role="alert">搜索失败，请稍后重试。</p>}
            {detail.isLoading ? (
              <ListRowsSkeleton rows={6} />
            ) : detail.data ? (
              <DocumentReader
                key={`${selected}-${search.version ?? 'latest'}-${search.line ?? 0}`}
                workspaceId={workspaceId}
                projectId={projectId}
                doc={detail.data}
                items={items}
                onOpen={open}
                line={search.line}
                version={search.version}
                tab={search.tab}
              />
            ) : (
              <EmptyState
                title="无法打开此版本"
                description="请选择其他文档，或重新加载。"
                action={<Button onClick={() => void detail.refetch()}>重试</Button>}
              />
            )}
          </div>
        </div>
      )}
    </PageShell>
  );
}
