import { setGitVisibility } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { useApiBaseUrl } from '../../../../core/api-context';
import { Button } from '../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { TagInput } from '../../../../shared/components/ui/tag-input';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { useRepoAction } from '../../api/management';
import { repoFields } from '../../api/validation';
import { ActionModal, Confirm, Failure, Field, Toggle } from '../../components/action';
import { GuestLink } from '../../components/clone';
import { Copy } from '../../components/common';
import { useMemberRepo } from '../../components/repository';

function sameTopics(a: readonly string[], b: readonly string[]) {
  return a.length === b.length && a.every((v, i) => v === b[i]);
}

export function Basics() {
  const { repo, client, scope: path, isAdmin, reader, mirror } = useMemberRepo();
  const [name, setName] = useState(repo.name);
  const [description, setDescription] = useState(repo.description);
  const [homepage, setHomepage] = useState(repo.homepage ?? '');
  const [topics, setTopics] = useState<string[]>(repo.topics ?? []);
  const [allowPrivateFork, toggle] = useState(repo.allowPrivateFork);
  const [branch, setBranch] = useState(repo.defaultBranch);
  const toast = useToastStore((s) => s.show);
  const editable = !!isAdmin && !repo.archivedAt && repo.state === 'ready';
  const branches = useQuery({ ...reader.branches(), enabled: editable });
  const options = branches.data?.items.map((b) => ({ id: b.name, label: b.name })) ?? [];
  const validName = repoFields.name.safeParse(name);
  const validHomepage = repoFields.homepage.safeParse(homepage);
  const normalizedTopics = [...new Set(topics.map((t) => t.trim().toLowerCase()).filter(Boolean))];
  const invalidTopic = normalizedTopics.find((t) => !repoFields.topic.safeParse(t).success);
  const topicsError =
    normalizedTopics.length > 20
      ? '最多添加 20 个主题标签'
      : invalidTopic
        ? `标签「${invalidTopic}」无效：仅支持小写字母、数字和短横线`
        : undefined;
  // Omit untouched fields so a concurrent metadata change isn't overwritten by the form snapshot.
  const body = {
    name: name.trim() !== repo.name ? name.trim() : undefined,
    description: description !== repo.description ? description : undefined,
    homepage: homepage.trim() !== (repo.homepage ?? '') ? homepage.trim() : undefined,
    topics: !sameTopics(normalizedTopics, repo.topics ?? []) ? normalizedTopics : undefined,
    allowPrivateFork: allowPrivateFork !== repo.allowPrivateFork ? allowPrivateFork : undefined,
  };
  const save = useRepoAction(
    path,
    () => setGitVisibility({ client, path, body }),
    () => toast('仓库资料已保存'),
  );
  return (
    <>
      <section className="repo-card repo-stack">
        <h2>基本资料</h2>
        {!editable ? (
          <>
            <div>
              {repo.name} · 默认分支 <code className="sm-mono">{repo.defaultBranch}</code>
            </div>
            <p>{repo.description || '暂无描述'}</p>
            {repo.homepage && (
              <p className="repo-sub">
                项目主页：
                <a
                  className="repo-link"
                  href={repo.homepage}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  {repo.homepage}
                </a>
              </p>
            )}
            {!isAdmin && <p className="repo-sub">仅仓库管理员可编辑资料、授权和分支保护。</p>}
          </>
        ) : (
          <>
            <Field
              label="仓库名称"
              value={name}
              set={setName}
              error={validName.error?.issues[0]?.message}
            />
            <Field label="描述" multi value={description} set={setDescription} limit={1000} />
            <Field
              label="项目主页"
              value={homepage}
              set={setHomepage}
              hint="例如 https://solomast.dev，留空可清除"
              error={validHomepage.error?.issues[0]?.message}
            />
            <div className="space-y-1">
              <label htmlFor="repo-topics-input" className="block text-[12.5px] font-medium">
                主题标签（Topics）
              </label>
              <TagInput
                id="repo-topics-input"
                value={topics}
                onChange={(next) => setTopics(next.map((t) => t.toLowerCase()))}
                placeholder="输入小写标签如 typescript、ai-agent，回车添加"
                maxTags={20}
                maxTagLength={35}
              />
              {topicsError && <p className="repo-error">{topicsError}</p>}
            </div>
            {repo.visibility === 'private' && (
              <Toggle checked={allowPrivateFork} set={toggle}>
                允许私有仓库派生
              </Toggle>
            )}
            <div className="repo-bar">
              <Button
                disabled={
                  !validName.success ||
                  !validHomepage.success ||
                  !!topicsError ||
                  save.isPending ||
                  Object.values(body).every((v) => v === undefined)
                }
                onClick={() => save.mutate()}
              >
                保存资料
              </Button>
              <Failure error={save.error} />
            </div>
            <div className="repo-bar">
              默认分支
              {options.length && !mirror ? (
                <PopoverSelect
                  ariaLabel="默认分支"
                  options={options}
                  value={branch}
                  onChange={setBranch}
                />
              ) : (
                <code className="sm-mono">{repo.defaultBranch}</code>
              )}
              {branch !== repo.defaultBranch && !mirror && (
                <Confirm
                  label="更新默认分支"
                  danger={false}
                  run={() => setGitVisibility({ client, path, body: { defaultBranch: branch } })}
                >
                  将 {branch} 设为默认分支？
                </Confirm>
              )}
            </div>
          </>
        )}
      </section>
      <Visibility editable={editable} />
    </>
  );
}

function Visibility({ editable }: { editable: boolean }) {
  const { repo, client, scope: path } = useMemberRepo();
  const [open, show] = useState(false);
  const [confirmed, set] = useState(false);
  const panel = useApiBaseUrl();
  const origin = new URL(panel || '/', globalThis.location?.href ?? 'https://localhost');
  const publish = repo.visibility !== 'public';
  const action = useRepoAction(
    path,
    () =>
      setGitVisibility({
        client,
        path,
        body: publish
          ? { visibility: 'public', confirmPublicHistory: true }
          : { visibility: 'private' },
      }),
    close,
  );
  function close() {
    show(false);
    set(false);
    action.reset();
  }
  return (
    <section className="repo-card repo-stack">
      <h2>可见性 · {publish ? '私有' : '公开'}</h2>
      {!publish && (
        <div className="repo-bar">
          <GuestLink repo={repo} />
          <Copy
            label="复制公开链接"
            text={new URL(`/public/repos/${path.workspaceId}/${repo.name}`, origin).href}
          />
        </div>
      )}
      {repo.forkPrivateUpstream ? (
        <p className="repo-sub">派生自私有仓库，必须保持私有。</p>
      ) : (
        editable && (
          <Button className="self-start" variant="secondary" onClick={() => show(true)}>
            {publish ? '切换为公开' : '切换为私有'}
          </Button>
        )
      )}
      {open && (
        <ActionModal
          title="更改可见性"
          action={action}
          close={close}
          disabled={publish && !confirmed}
          danger
          submit={publish ? '确认公开' : '确认转为私有'}
        >
          {publish ? (
            <>
              <p className="text-[var(--sm-tint-amber-fg)]">
                公开后完整提交历史与公开 PR 将对匿名访客可读。请核对历史中是否含有密钥或敏感信息。
              </p>
              <Toggle checked={confirmed} set={set}>
                已核对并同意公开完整历史
              </Toggle>
            </>
          ) : (
            <p>转为私有后，访客将无法再访问此仓库。</p>
          )}
        </ActionModal>
      )}
    </section>
  );
}
