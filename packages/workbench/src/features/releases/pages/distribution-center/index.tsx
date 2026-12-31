import type { DistributionReleaseItem } from '@solomast/api-client';
import { useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { PlusIcon } from '../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { EmptyState, SegmentedControl } from '../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  useDistributionApps,
  useDistributionMutations,
  useDistributionProjects,
  useDistributionReleases,
} from '../../api/use-releases';
import { CreateAppModal } from './dialogs/create-app-dialog';
import { CreateReleaseModal, UploadArtifactModal } from './dialogs/release-file-dialogs';
import { ReleasesList } from './sections/releases-list';
import { UpdateSimulator } from './sections/update-simulator';

type DistView = 'releases' | 'updater';

/** Application distribution, multi-platform binaries, rollout, circuit-breaker, and auto-update center. */
export function DistributionCenterPage() {
  const { workspace } = useWorkspace();
  const showToast = useToastStore((s) => s.show);
  const mut = useDistributionMutations(workspace.id);

  const appsQ = useDistributionApps(workspace.id);
  const projectsQ = useDistributionProjects(workspace.id);
  const apps = appsQ.data ?? [];
  const projects = projectsQ.data ?? [];

  const [selectedAppId, setSelectedAppId] = useState('');
  const [view, setView] = useState<DistView>('releases');
  const [createAppOpen, setCreateAppOpen] = useState(false);
  const [createRelOpen, setCreateRelOpen] = useState(false);
  const [uploadTarget, setUploadTarget] = useState<DistributionReleaseItem | null>(null);

  const activeApp = apps.find((a) => a.id === selectedAppId) ?? apps[0];
  const releasesQ = useDistributionReleases(workspace.id, activeApp?.id ?? '');
  const releases = releasesQ.data ?? [];
  const origin = typeof window !== 'undefined' ? window.location.origin : '';
  const publicPortalUrl = activeApp ? `${origin}/public/downloads/${activeApp.slug}` : '';

  const togglePublic = () => {
    if (!activeApp) return;
    mut.updateAppMut.mutate(
      { appId: activeApp.id, body: { publicEnabled: !activeApp.publicEnabled } },
      {
        onSuccess: () =>
          showToast(activeApp.publicEnabled ? '已关闭公开下载页' : '已开启公开下载页'),
        onError: (err) => showToast(err.message),
      },
    );
  };

  return (
    <PageShell
      title="制品与分发"
      actions={
        <>
          <Button variant="secondary" onClick={() => setCreateAppOpen(true)}>
            <PlusIcon size={14} />
            新建分发应用
          </Button>
          {activeApp ? (
            <Button onClick={() => setCreateRelOpen(true)}>
              <PlusIcon size={14} />
              发布新版本
            </Button>
          ) : null}
        </>
      }
    >
      {apps.length === 0 ? (
        <EmptyState
          title="尚未创建软件分发应用"
          description="创建应用后可上传 macOS / Windows / Linux 安装包，配置灰度与熔断策略，并提供公开下载页与自动更新接口。"
          action={
            <Button variant="secondary" onClick={() => setCreateAppOpen(true)}>
              新建分发应用
            </Button>
          }
        />
      ) : (
        <>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-2">
              <PopoverSelect
                ariaLabel="切换分发应用"
                prefixLabel="应用"
                value={activeApp?.id ?? ''}
                options={apps.map((a) => ({ id: a.id, label: a.name }))}
                onChange={setSelectedAppId}
              />
              <SegmentedControl<DistView>
                ariaLabel="分发视图"
                value={view}
                options={[
                  { id: 'releases', label: '版本与安装包', count: releases.length },
                  { id: 'updater', label: '自动更新测试与接入' },
                ]}
                onChange={setView}
              />
            </div>
            <Button
              size="sm"
              variant="ghost"
              onClick={() => {
                void appsQ.refetch();
                void releasesQ.refetch();
              }}
            >
              刷新
            </Button>
          </div>

          {activeApp ? (
            <div className="flex flex-wrap items-center gap-2.5 border-b border-[var(--sm-hairline)] pb-3 text-[13px]">
              <span className="font-semibold text-[var(--sm-text)]">{activeApp.name}</span>
              <Badge tone={activeApp.publicEnabled ? 'ok' : 'neutral'}>
                {activeApp.publicEnabled ? '公开下载页已开启' : '仅内部访问'}
              </Badge>
              <span className="text-[12.5px] text-[var(--sm-text-muted)]">
                最新 {activeApp.latestVersion || '未发布'} · 累计下载 {activeApp.totalDownloads} 次
              </span>
              <div className="ml-auto flex flex-wrap items-center gap-1.5">
                {activeApp.publicEnabled ? (
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => {
                      void navigator.clipboard?.writeText(publicPortalUrl);
                      showToast('公开下载页链接已复制');
                    }}
                  >
                    复制公开下载页
                  </Button>
                ) : null}
                <Button size="sm" variant="secondary" onClick={togglePublic}>
                  {activeApp.publicEnabled ? '关闭公开页' : '开启公开页'}
                </Button>
              </div>
            </div>
          ) : null}

          {activeApp && view === 'releases' ? (
            <ReleasesList
              workspaceId={workspace.id}
              appId={activeApp.id}
              releases={releases}
              onCreateRelease={() => setCreateRelOpen(true)}
              onUploadFile={setUploadTarget}
            />
          ) : null}

          {activeApp && view === 'updater' ? (
            <UpdateSimulator workspaceId={workspace.id} app={activeApp} />
          ) : null}
        </>
      )}

      <CreateAppModal
        open={createAppOpen}
        workspaceId={workspace.id}
        projects={projects}
        onClose={() => setCreateAppOpen(false)}
        onCreated={setSelectedAppId}
      />
      {activeApp ? (
        <CreateReleaseModal
          open={createRelOpen}
          workspaceId={workspace.id}
          appId={activeApp.id}
          onClose={() => setCreateRelOpen(false)}
        />
      ) : null}
      {activeApp && uploadTarget ? (
        <UploadArtifactModal
          open={Boolean(uploadTarget)}
          workspaceId={workspace.id}
          appId={activeApp.id}
          releaseId={uploadTarget.id}
          versionLabel={uploadTarget.version}
          onClose={() => setUploadTarget(null)}
        />
      ) : null}
    </PageShell>
  );
}
