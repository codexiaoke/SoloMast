import {
  deleteGitAttachment,
  deleteGitRelease,
  type GitRelease,
  updateGitRelease,
} from '@solomast/api-client';
import { useState } from 'react';
import { Button } from '../../../../shared/components/ui/button';
import { useRepoAction } from '../../api/management';
import { Confirm, Failure } from '../../components/action';
import { Releases } from '../../components/releases-list';
import { type RepoPageProps, useMemberRepo, WorkspaceRepo } from '../../components/repository';
import { Editor } from './editor';
import { Upload } from './upload';

export function RepoReleasesPage(props: RepoPageProps) {
  return (
    <WorkspaceRepo {...props}>
      <ManagedReleases />
    </WorkspaceRepo>
  );
}

function ManagedReleases() {
  const { client, scope, writable } = useMemberRepo();
  const [editor, setEditor] = useState<{ release?: GitRelease; first?: () => void }>();
  return (
    <>
      <Releases
        manage={
          writable
            ? {
                create: (first) => <Button onClick={() => setEditor({ first })}>新建版本</Button>,
                actions: (r) => <Actions release={r} edit={() => setEditor({ release: r })} />,
                remove: (r, f) => (
                  <Confirm
                    label="删除附件"
                    run={() =>
                      deleteGitAttachment({
                        client,
                        path: { ...scope, releaseId: r.id, attachmentId: f.id },
                      })
                    }
                  >
                    确认永久删除附件「{f.filename}」？
                  </Confirm>
                ),
              }
            : undefined
        }
      />
      {writable && editor && (
        <Editor release={editor.release} close={() => setEditor(undefined)} first={editor.first} />
      )}
    </>
  );
}
function Actions({ release: r, edit }: { release: GitRelease; edit: () => void }) {
  const { client, scope } = useMemberRepo();
  const path = { ...scope, releaseId: r.id };
  const publish = useRepoAction(scope, () =>
    updateGitRelease({ client, path, body: { draft: false } }),
  );
  return (
    <>
      <div className="repo-bar">
        {r.draft && (
          <Button
            size="sm"
            disabled={publish.isPending || r.tagState !== 'matched'}
            onClick={() => publish.mutate()}
          >
            发布
          </Button>
        )}
        <Button size="sm" variant="secondary" onClick={edit}>
          编辑
        </Button>
        <Upload releaseId={r.id} />
        <div className="ml-auto">
          <Confirm label="删除版本" run={() => deleteGitRelease({ client, path })}>
            将删除「{r.title}」及所有附件，保留 Git 标签。
          </Confirm>
        </div>
      </div>
      {r.draft && r.tagState !== 'matched' && (
        <p className="repo-sub">请核对标签并重新保存草稿后再发布。</p>
      )}
      <Failure error={publish.error} />
    </>
  );
}
