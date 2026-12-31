import { type GitMirror, type GitMirrorResult, triggerGitMirrorSync } from '@solomast/api-client';
import { useState } from 'react';
import { Confirm, Toggle } from '../../components/action';
import { MissingLfs } from '../../components/missing-lfs';
import { useMemberRepo } from '../../components/repository';

const actions = {
  noop: '无变更',
  create: '创建',
  fast_forward: '快进',
  delete: '删除',
  diverged: '已分叉',
  non_fast_forward: '非快进',
  tag_changed: '标签已变更',
};
export function Report({ mirror, result }: { mirror: GitMirror; result: GitMirrorResult }) {
  const { client, scope } = useMemberRepo();
  const [selected, setSelected] = useState<string[]>([]);
  const canApprove = mirror.enabled && mirror.status === 'paused' && !!result.reportDigest;
  const approved = result.blocked.filter(
    (r) =>
      canApprove &&
      selected.includes(r.name) &&
      r.targetOid &&
      r.blockedReason !== 'protection_rule',
  );
  if (!result.blocked.length && !result.missingLfs.length) return null;
  return (
    <>
      <MissingLfs items={result.missingLfs} />
      {!!result.blocked.length && (
        <section className="repo-well space-y-3">
          <h3 className="text-[var(--sm-tint-amber-fg)]">阻断引用 · {result.blocked.length}</h3>
          {result.blocked.map((ref) => (
            <div className="repo-row space-y-1" key={ref.name}>
              <p className="sm-mono">
                {ref.name} · {actions[ref.action]}
              </p>
              <p className="repo-sub sm-mono">
                来源 {ref.sourceOid || '不存在'}
                <br />
                目标 {ref.targetOid || '不存在'}
              </p>
              {ref.blockedReason === 'protection_rule' ? (
                <p className="repo-sub">分支保护禁止覆盖</p>
              ) : (
                <>
                  <p className="repo-sub">{ref.blockedReason}</p>
                  {canApprove && ref.targetOid && (
                    <Toggle
                      checked={selected.includes(ref.name)}
                      set={(on) =>
                        setSelected(
                          on ? [...selected, ref.name] : selected.filter((n) => n !== ref.name),
                        )
                      }
                    >
                      批准本次{ref.action === 'delete' ? '删除' : '覆盖'} {ref.name}
                    </Toggle>
                  )}
                </>
              )}
            </div>
          ))}
          {!!approved.length && (
            <Confirm
              label="强制同步所选引用"
              run={() =>
                triggerGitMirrorSync({
                  client,
                  path: { ...scope, mirrorId: mirror.id },
                  body: {
                    approvedReportDigest: result.reportDigest,
                    approvedForceRefs: Object.fromEntries(
                      approved.map((r) => [r.name, r.targetOid]),
                    ),
                  },
                })
              }
            >
              本次将强制覆盖或删除以下目标引用，可能丢失历史记录。审批仅生效一次。
              {approved.map((r) => (
                <p className="sm-mono break-all" key={r.name}>
                  {r.name} · {actions[r.action]} · {r.targetOid}
                </p>
              ))}
            </Confirm>
          )}
        </section>
      )}
    </>
  );
}
