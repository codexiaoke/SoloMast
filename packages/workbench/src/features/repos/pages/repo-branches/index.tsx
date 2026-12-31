import { deleteGitBranch, deleteGitTag, setGitVisibility } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { matchesBranch, protectionOptions } from '../../api/management';
import { Confirm } from '../../components/action';
import { Branches } from '../../components/catalog';
import { Archives } from '../../components/clone';
import { type RepoPageProps, useMemberRepo, WorkspaceRepo } from '../../components/repository';
import { target } from '../../navigation';
import { CreateRef } from './create-ref';

export function RepoBranchesPage(props: RepoPageProps) {
  return (
    <WorkspaceRepo {...props}>
      <ManageRefs />
    </WorkspaceRepo>
  );
}
type Kind = '分支' | '标签';
function ManageRefs() {
  const { scope: path, client, writable, isAdmin } = useMemberRepo();
  const rules = useQuery({ ...protectionOptions(client, path), enabled: !!isAdmin });
  const [create, set] = useState<Kind>();
  return (
    <>
      <Branches
        create={(kind) =>
          writable && (
            <Button
              size="sm"
              variant={kind === '分支' ? 'primary' : 'secondary'}
              onClick={() => set(kind)}
            >
              新建{kind}
            </Button>
          )
        }
        branchActions={(b) => {
          const matched = rules.data?.items.filter((r) => matchesBranch(r.pattern, b.name));
          return (
            <div className="repo-bar">
              {!!matched?.length && <Badge tone="warn">受保护</Badge>}
              <Link className="repo-link text-[12px]" {...target(path, 'code', { ref: b.name })}>
                代码
              </Link>
              {writable && !b.isDefault && (
                <>
                  <Link
                    className="repo-link text-[12px]"
                    {...target(path, 'pulls', { fromBranch: b.name })}
                  >
                    发起 PR
                  </Link>
                  {isAdmin && (
                    <Confirm
                      label="设为默认"
                      danger={false}
                      run={() =>
                        setGitVisibility({ client, path, body: { defaultBranch: b.name } })
                      }
                    >
                      将 {b.name} 设为默认分支？新克隆和合并请求将默认使用此分支。
                    </Confirm>
                  )}
                  {!matched?.some((r) => r.denyDelete) && (
                    <Confirm
                      label="删除分支"
                      run={() =>
                        deleteGitBranch({
                          client,
                          path,
                          body: { name: b.name, expectedOid: b.oid },
                        })
                      }
                    >
                      确认删除分支 {b.name}（{b.oid.slice(0, 8)}）？
                    </Confirm>
                  )}
                </>
              )}
            </div>
          );
        }}
        tagActions={(t) => (
          <div className="repo-bar">
            <Link
              className="repo-link text-[12px]"
              {...target(path, 'code', { ref: `refs/tags/${t.name}` })}
            >
              代码
            </Link>
            <Archives revision={`refs/tags/${t.name}`} />
            {writable && (
              <Confirm
                label="删除标签"
                run={() =>
                  deleteGitTag({ client, path, body: { name: t.name, expectedOid: t.oid } })
                }
              >
                确认删除标签 {t.name}（{t.oid.slice(0, 8)}）？
              </Confirm>
            )}
          </div>
        )}
      />
      {create && writable && <CreateRef kind={create} close={() => set(undefined)} />}
    </>
  );
}
