import { applyGitWebCommit, type GitWebCommitRequest, isConflictError } from '@solomast/api-client';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { z } from 'zod';
import { useApiClient } from '../../../core/api-context';
import { Button } from '../../../shared/components/ui/button';
import { Modal } from '../../../shared/components/ui/dialog-shells';
import { type Draft, readUpload, webCommit } from '../api/commit';
import { repoKey, type WorkspaceScope } from '../api/reader';
import { target } from '../navigation';
import { errorText } from './common';
import { useRepo } from './repository';

const labels = { create: '新建文件', update: '编辑文件', delete: '删除文件', upload: '上传文件' };
const schema = z.object({
  title: z.string().trim().min(1, '请输入提交标题'),
  path: z
    .string()
    .refine(
      (p) =>
        p.split('/').every((s) => !!s && s !== '.' && s !== '..' && s.toLowerCase() !== '.git'),
      '请输入有效的仓库相对路径',
    ),
});

export function EditDialog({
  scope,
  draft,
  close,
}: {
  scope: WorkspaceScope;
  draft: Draft;
  close: () => void;
}) {
  const client = useApiClient();
  const cache = useQueryClient();
  const navigate = useNavigate();
  const { refName } = useRepo();
  const [path, setPath] = useState(draft.path);
  const [file, setFile] = useState<File>();
  const [error, setError] = useState('');
  const remove = draft.kind === 'delete';
  const upload = draft.kind === 'upload';
  const refresh = () => cache.invalidateQueries({ queryKey: repoKey(scope) });
  const save = useMutation({
    mutationKey: [...repoKey(scope), 'write'],
    gcTime: 0,
    mutationFn: async (body: GitWebCommitRequest) => {
      if (new Blob([JSON.stringify(body)]).size > 2 * 1024 * 1024) throw new RangeError();
      return applyGitWebCommit({ client, path: scope, body });
    },
    onSuccess: async (result) => {
      await Promise.all([
        refresh(),
        cache.invalidateQueries({ queryKey: [scope.workspaceId, 'repos', 'list'] }),
      ]);
      close();
      void navigate(target(scope, 'commits', { commit: result.commitOid, ref: result.branch }));
    },
  });
  return (
    <Modal
      open
      className="max-w-3xl"
      title={labels[draft.kind]}
      subtitle={`目标分支 · ${refName} · ${draft.head?.slice(0, 8) ?? '首次提交'}`}
      onClose={() => {
        if (!save.isPending) close();
      }}
    >
      <form
        className="repo-stack text-[13px]"
        noValidate
        onSubmit={async (e) => {
          e.preventDefault();
          if (save.isPending) return;
          const form = new FormData(e.currentTarget);
          const parsed = schema.safeParse({ path, title: form.get('title') });
          if (!parsed.success) {
            setError(parsed.error.issues[0]?.message ?? '请检查输入');
            return;
          }
          if (upload && !file) {
            setError('请选择要上传的文件');
            return;
          }
          setError('');
          const message = [parsed.data.title, String(form.get('body')).trim()]
            .filter(Boolean)
            .join('\n\n');
          try {
            const content = file ? await readUpload(file) : String(form.get('content') ?? '');
            save.mutate(webCommit(draft, refName, path, content, message));
          } catch {
            setError('读取文件失败，请重新选择');
          }
        }}
      >
        {upload && (
          <label className="repo-well cursor-pointer">
            <input
              className="sr-only"
              type="file"
              onChange={(e) => {
                const selected = e.target.files?.[0];
                setFile(undefined);
                if (!selected) return;
                if (selected.size > 1572864) {
                  setError('文件过大，请通过 Git 客户端推送');
                  return;
                }
                setError('');
                setFile(selected);
                setPath(draft.path + selected.name);
              }}
            />
            {file?.name ?? '点击选择本地文件'}
          </label>
        )}
        <label className="grid gap-1">
          文件路径
          <input
            className="repo-field sm-mono"
            readOnly={!!draft.blob}
            value={path}
            onChange={(e) => setPath(e.target.value)}
          />
        </label>
        {remove ? (
          <p className="repo-error">确认从目标分支删除此文件？提交后只能通过历史版本找回。</p>
        ) : (
          !upload && (
            <textarea
              aria-label="文件内容"
              name="content"
              spellCheck={false}
              wrap="off"
              className="repo-field sm-mono h-[36vh] leading-5"
              defaultValue={draft.blob?.content}
            />
          )
        )}
        <input
          aria-label="提交标题"
          className="repo-field"
          placeholder="提交标题（必填）"
          name="title"
          defaultValue={remove ? `删除 ${path}` : ''}
        />
        <textarea
          aria-label="提交正文"
          className="repo-field"
          placeholder="提交正文（可选）"
          name="body"
        />
        {(error || save.error) && (
          <p className="repo-error" role="alert">
            {error ||
              (save.error instanceof RangeError
                ? '提交超过 2 MiB，请使用 Git 客户端推送'
                : errorText(save.error))}
          </p>
        )}
        <div className="repo-bar justify-end">
          {isConflictError(save.error) && (
            <Button
              variant="secondary"
              onClick={() => {
                void refresh();
                close();
              }}
            >
              放弃草稿并刷新
            </Button>
          )}
          <Button variant="ghost" disabled={save.isPending} onClick={close}>
            取消
          </Button>
          <Button
            variant={remove ? 'danger-outline' : 'primary'}
            type="submit"
            disabled={save.isPending}
          >
            {save.isPending ? '提交中…' : remove ? '确认删除并提交' : '提交更改'}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
