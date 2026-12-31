import { createGitBranch, createGitTag } from '@solomast/api-client';
import { useState } from 'react';
import { ComboboxInput } from '../../../../shared/components/ui/combobox-input';
import { useRepoAction } from '../../api/management';
import { repoFields, tagName } from '../../api/validation';
import { ActionModal, Field } from '../../components/action';
import { useRefs } from '../../components/ref-picker';
import { useMemberRepo } from '../../components/repository';

type Kind = '分支' | '标签';

export function CreateRef({ kind, close }: { kind: Kind; close: () => void }) {
  const { scope: path, client, repo } = useMemberRepo();
  const { options } = useRefs();
  const [name, setName] = useState('');
  const [ref, setRef] = useState(repo.defaultBranch);
  const [message, setMessage] = useState('');
  const tag = kind === '标签';
  const valid = (tag ? tagName : repoFields.defaultBranch).safeParse(name);
  const action = useRepoAction(
    path,
    () =>
      tag
        ? createGitTag({
            client,
            path,
            body: {
              name: name.trim(),
              targetRef: ref.trim(),
              annotated: !!message.trim(),
              message: message.trim() || undefined,
            },
          })
        : createGitBranch({ client, path, body: { name: name.trim(), startRef: ref.trim() } }),
    close,
  );
  return (
    <ActionModal
      title={`新建${kind}`}
      close={close}
      action={action}
      disabled={!valid.success || !ref.trim()}
      submit="创建"
    >
      <Field
        label={`${kind}名`}
        value={name}
        set={setName}
        error={name && !valid.success ? `请输入有效的${kind}名` : undefined}
      />
      <div className="space-y-1">
        <p className="repo-sub">{tag ? '目标' : '来源'}分支、标签或提交 SHA</p>
        <ComboboxInput
          ariaLabel="来源版本"
          placeholder="选择或输入版本"
          maxLength={1024}
          suggestions={options.map((o) => o.value)}
          value={ref}
          onChange={setRef}
        />
      </div>
      {tag && <Field label="附注消息（留空创建轻量标签）" multi value={message} set={setMessage} />}
    </ActionModal>
  );
}
