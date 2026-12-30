import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';

import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { PreviewDataBanner } from '../../../../shared/components/ui/preview-banner';
import { SegmentedControl } from '../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  INITIAL_PRS,
  INITIAL_REPOS,
  type PullRequestItem,
  ReposListsSection,
} from './sections/repos-lists-section';

/** Global Git repositories, Pull Request reviews, and mirror sync page under the Projects pillar. */
export function ReposCenterPage() {
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);
  const [tab, setTab] = useState<'repos' | 'prs' | 'mirrors'>('repos');
  const [query, setQuery] = useState('');
  const [prs, setPrs] = useState<PullRequestItem[]>([...INITIAL_PRS]);

  const openPrCount = prs.filter((p) => p.status !== 'merged').length;

  return (
    <PageShell
      title="代码仓库"
      actions={
        <>
          <SegmentedControl
            ariaLabel="切换代码仓库视图"
            value={tab}
            onChange={setTab}
            options={[
              { id: 'repos', label: '全部仓库', count: INITIAL_REPOS.length },
              { id: 'prs', label: 'PR 评审', count: openPrCount },
              {
                id: 'mirrors',
                label: '镜像备份',
                count: INITIAL_REPOS.filter((r) => r.mirrorEnabled).length,
              },
            ]}
          />
          <Button
            variant="primary"
            size="md"
            onClick={() => void navigate({ to: '/projects/import' })}
          >
            + 导入仓库
          </Button>
        </>
      }
    >
      <PreviewDataBanner
        milestone="Git 仓库镜像与 PR 评审流将在 M4（B12–B13）接入真实后端"
        detail="当前为预览数据"
      />
      <ReposListsSection
        tab={tab}
        repos={INITIAL_REPOS}
        prs={prs}
        query={query}
        onQueryChange={setQuery}
        onSyncRepo={(name) => showToast(`已同步 ${name}`)}
        onMergePr={(prId, title) => {
          setPrs((prev) =>
            prev.map((item) => (item.id === prId ? { ...item, status: 'merged' } : item)),
          );
          showToast(`已合并 PR：${title}`);
        }}
      />
    </PageShell>
  );
}
