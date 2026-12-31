import { createGitRelease, type GitRelease, updateGitRelease } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { ComboboxInput } from '../../../../shared/components/ui/combobox-input';
import { useRepoAction } from '../../api/management';
import { tagName } from '../../api/validation';
import { ActionModal, Field, Toggle } from '../../components/action';
import { useMemberRepo } from '../../components/repository';

export function Editor({
  release,
  close,
  first,
}: {
  release?: GitRelease;
  close: () => void;
  first?: () => void;
}) {
  const { client, scope, reader, repo } = useMemberRepo();
  const editable = !release || release.draft;
  const tags = useQuery({ ...reader.tags(), enabled: editable });
  const [tag, setTag] = useState(release?.tagName ?? '');
  const [target, setTarget] = useState(repo.defaultBranch);
  const [title, setTitle] = useState(release?.title ?? '');
  const [body, setBody] = useState(release?.body ?? '');
  const [draft, setDraft] = useState(release?.draft ?? true);
  const [prerelease, setPre] = useState(release?.prerelease ?? false);
  const names = tags.data?.items.map((t) => t.name) ?? [];
  const createTag = editable && !!tags.data && !names.includes(tag.trim());
  const validTag = tagName.safeParse(tag).success;
  const changed =
    release?.draft && (tag.trim() !== release.tagName || release.tagState !== 'matched');
  const save = useRepoAction(
    scope,
    () => {
      const fields = { title: title.trim(), body, draft, prerelease };
      const pin = { tagName: tag.trim(), targetRef: createTag ? target.trim() : undefined };
      return release
        ? updateGitRelease({
            client,
            path: { ...scope, releaseId: release.id },
            body: { ...fields, ...(editable && draft && changed ? pin : {}) },
          })
        : createGitRelease({ client, path: scope, body: { ...fields, ...pin } });
    },
    () => {
      first?.();
      close();
    },
  );
  return (
    <ActionModal
      title={release ? '编辑版本' : '新建版本'}
      close={close}
      action={save}
      submit={draft ? '保存草稿' : editable ? '立即发布' : '保存修改'}
      disabled={
        !title.trim() || !validTag || (createTag && !target.trim()) || (!!changed && !draft)
      }
    >
      {editable ? (
        <div className="space-y-1">
          <span className="repo-sub">版本标签</span>
          <ComboboxInput
            ariaLabel="版本标签"
            placeholder="选择或输入标签名"
            value={tag}
            onChange={setTag}
            suggestions={names}
            maxLength={255}
            invalid={!!tag && !validTag}
          />
          {tag && !validTag && <p className="repo-error">请输入有效标签名</p>}
          {tags.error && <p className="repo-sub">无法读取标签列表，可手动输入已有标签。</p>}
          {createTag && <Field label="创建标签所用的分支或提交" value={target} set={setTarget} />}
          {changed && <p className="repo-sub">请先保存草稿以重新固定标签，再发布版本。</p>}
        </div>
      ) : (
        <p className="sm-mono">
          {tag} · {release.commitOid.slice(0, 8)}
        </p>
      )}
      <Field label="标题" value={title} set={setTitle} limit={255} />
      <Field label="发布说明（Markdown）" value={body} set={setBody} multi limit={50000} />
      {editable && (
        <Toggle checked={draft} set={setDraft}>
          保存为草稿
        </Toggle>
      )}
      <Toggle checked={prerelease} set={setPre}>
        预发布
      </Toggle>
    </ActionModal>
  );
}
