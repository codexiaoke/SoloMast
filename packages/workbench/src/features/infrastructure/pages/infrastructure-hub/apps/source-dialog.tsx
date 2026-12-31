import { useMemo, useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import type { SourceDraft } from './sources';
import { field, message, muted, useStoreChange } from './store';
import { jsonIssue, readCompose, TemplateCode } from './template-code';

const titles = {
  add: '添加应用源',
  template: '导入模板',
  import: '导入模板',
  export: '导出应用目录',
  forget: '移除应用源',
};
export function SourceDialog({
  draft,
  close,
  saved,
}: {
  draft: SourceDraft;
  close: () => void;
  saved: (local: boolean) => void;
}) {
  const [action, setAction] = useState(draft.action);
  const [name, setName] = useState('');
  const [url, setUrl] = useState('');
  const [token, setToken] = useState('');
  const [compose, setCompose] = useState('');
  const [catalog, setCatalog] = useState(draft.catalog ?? '');
  const [fileError, setFileError] = useState('');
  const mutation = useStoreChange();
  const local = action === 'template' || action === 'import';
  const source = draft.source;
  const text = action === 'template' ? compose : catalog;
  const issue = useMemo(() => {
    if (!local || !text) return;
    return action === 'template' ? readCompose(text).issue : jsonIssue(text);
  }, [local, action, text]);
  const update = action === 'template' ? setCompose : setCatalog;
  const content = JSON.stringify({ releases: source?.releases }, null, 2);
  function submit() {
    if (action === 'export') {
      const a = document.createElement('a');
      a.href = URL.createObjectURL(new Blob([content], { type: 'application/json' }));
      a.download = 'index.json';
      a.click();
      URL.revokeObjectURL(a.href);
      close();
      return;
    }
    mutation.mutate(
      {
        action,
        id: source?.id,
        generation: source?.revision,
        name: name.trim(),
        url,
        token,
        compose: action === 'template' ? compose : undefined,
        catalog: action === 'import' ? catalog : undefined,
      },
      { onSuccess: () => saved(local || source?.kind === 'local') },
    );
  }
  const pending = mutation.isPending;
  return (
    <Modal
      open
      onClose={() => {
        if (!pending) close();
      }}
      className={local || action === 'export' ? '[--sm-modal-width:760px]' : ''}
      title={titles[action]}
      footer={
        <>
          <Button variant="ghost" disabled={pending} onClick={close}>
            取消
          </Button>
          <Button
            variant={action === 'forget' ? 'danger-outline' : 'primary'}
            disabled={
              pending ||
              (local && (!!issue || !text.trim() || !name.trim())) ||
              (action === 'add' && (!name.trim() || !url))
            }
            onClick={submit}
          >
            {pending
              ? '处理中…'
              : local
                ? '保存模板'
                : action === 'export'
                  ? '下载 index.json'
                  : action === 'forget'
                    ? '确认移除'
                    : '添加并同步'}
          </Button>
        </>
      }
    >
      <div className="space-y-4 text-[13px]">
        {action === 'forget' && (
          <p>
            移除「{source?.name}」后，将无法从此来源安装或更新。已安装实例、配置历史和数据卷会保留。
          </p>
        )}
        {action === 'export' && (
          <>
            <p className={muted}>
              请核对模板内容。导出文件不包含实例参数、生成的密码或应用源令牌。
            </p>
            <TemplateCode label="导出内容" json value={content} />
          </>
        )}
        {local && (
          <SegmentedControl<'template' | 'import'>
            value={action === 'template' ? 'template' : 'import'}
            onChange={(v) => {
              mutation.reset();
              setAction(v);
              setFileError('');
            }}
            ariaLabel="模板格式"
            options={[
              { id: 'template', label: 'Docker Compose' },
              { id: 'import', label: 'SoloMast 目录' },
            ]}
          />
        )}
        {(action === 'add' || local) && (
          <label className="block space-y-1.5">
            <span>{local ? '模板名称' : '应用源名称'}</span>
            <input
              className={field}
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={local ? '例如 开发环境' : '例如 团队应用库'}
            />
          </label>
        )}
        {action === 'add' && (
          <>
            <label className="block space-y-1.5">
              <span>目录地址</span>
              <input
                type="url"
                className={field}
                value={url}
                placeholder="https://example.com/index.json"
                onChange={(e) => setUrl(e.target.value)}
              />
              <p className={muted}>
                填写 HTTPS 索引或 Git 仓库的原始文件地址。仅添加你信任的来源。
              </p>
            </label>
            <label className="block space-y-1.5">
              <span>私有源令牌（选填）</span>
              <input
                type="password"
                autoComplete="new-password"
                className={field}
                value={token}
                onChange={(e) => setToken(e.target.value)}
                placeholder="公开目录留空，私有目录使用 Bearer 令牌"
              />
            </label>
          </>
        )}
        {local && (
          <>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span>模板内容</span>
              <label className="cursor-pointer text-[var(--sm-tint-indigo-fg)]">
                选择文件
                <input
                  type="file"
                  className="sr-only"
                  accept={action === 'template' ? '.yaml,.yml' : '.json'}
                  onChange={async (e) => {
                    const file = e.target.files?.[0];
                    if (!file) return;
                    if (file.size > (action === 'template' ? 65536 : 1048576)) {
                      setFileError('文件过大，请检查模板大小。');
                      return;
                    }
                    setFileError('');
                    update(await file.text());
                  }}
                />
              </label>
            </div>
            <TemplateCode
              key={action}
              label="模板内容"
              json={action === 'import'}
              issue={issue}
              disabled={pending}
              value={text}
              change={(next) => {
                update(next);
                setFileError('');
              }}
              placeholder={
                action === 'template'
                  ? `services:\n  web:\n    image: nginx:1.28-alpine\n    ports:\n      - "127.0.0.1:\${PORT:-8080}:80"`
                  : '粘贴从应用源导出的 JSON 目录'
              }
            />
            <p className={muted}>
              {action === 'template'
                ? `支持多个服务、depends_on 和命名卷。请用 \${PORT:-8080} 设置端口，用 \${PASSWORD} 代替密码。`
                : '将整个目录保存为本地模板，后续可按应用选择版本。'}
            </p>
          </>
        )}
        {(fileError || mutation.error) && (
          <p role="alert" className="text-[var(--sm-tint-coral-fg)]">
            {fileError || message(mutation.error)}
          </p>
        )}
      </div>
    </Modal>
  );
}
