import { diffLines } from 'diff';
import { useEffect, useMemo, useRef, useState } from 'react';
import { Button } from '../../../../shared/components/ui/button';
import { Modal } from '../../../../shared/components/ui/dialog-shells';
import { DiffViewer } from '../../../../shared/components/ui/diff-viewer';
import { useDeviceAction } from '../../api/registry';
import { bytes, field, muted } from './display';
import { absolute, decode, download, join, validName } from './file-model';

export type Draft = { readOnly?: boolean; name: string; revision: string; payload: string };
function preview(file: Draft) {
  const data = decode(file.payload);
  const image = /\.(png|jpe?g|webp|gif)$/i.exec(file.name);
  if (image && data.length) return { src: `data:image/${image[1]};base64,${file.payload}` };
  if (data.length > 262144 || data.includes(0)) return {};
  try {
    return { text: new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(data) };
  } catch {
    return {};
  }
}
export function FileEditor({
  id,
  root,
  dir,
  file,
  close,
}: {
  id: string;
  root: string;
  dir: string;
  file: Draft;
  close: () => void;
}) {
  const initial = useMemo(() => preview(file), [file]);
  const [text, setText] = useState(initial.text ?? '');
  const [name, setName] = useState(file.name);
  const [compare, setCompare] = useState(false);
  const [confirm, discard] = useState(false);
  const [error, setError] = useState('');
  const numbers = useRef<HTMLPreElement>(null);
  const op = useDeviceAction(id);
  const dirty = (text !== initial.text && initial.text !== undefined) || name !== file.name;
  // Preserve Windows line endings when the browser normalizes textarea edits.
  const content = initial.text?.includes('\r\n') ? text.replace(/\r?\n/g, '\r\n') : text;
  const size = new TextEncoder().encode(content).length;
  // Browser reload bypasses the explicit discard dialog.
  useEffect(() => {
    if (!dirty) return;
    const guard = (event: BeforeUnloadEvent) => event.preventDefault();
    window.addEventListener('beforeunload', guard);
    return () => window.removeEventListener('beforeunload', guard);
  }, [dirty]);
  const lines = useMemo(
    () =>
      text
        .split('\n')
        .map((_, i) => i + 1)
        .join('\n'),
    [text],
  );
  const changes = useMemo(() => {
    if (!compare) return [];
    const parts = diffLines(initial.text ?? '', text, { timeout: 120, maxEditLength: 3000 });
    return parts?.flatMap((p) =>
      p.value
        .replace(/\n$/, '')
        .split('\n')
        .map((line) => ({
          kind: p.added ? ('add' as const) : p.removed ? ('del' as const) : ('ctx' as const),
          text: line,
        })),
    );
  }, [compare, initial.text, text]);
  function save() {
    if (file.readOnly || op.isPending || initial.text === undefined || !dirty) return;
    if (!validName(name)) {
      setError('请输入文件名，不包含路径。');
      return;
    }
    if (size > 262144) {
      setError('文本超过 256 KiB，请缩小后保存。');
      return;
    }
    op.mutate(
      { action: 'save', target: join(dir, name), revision: file.revision, content },
      {
        onSuccess: close,
        onError: () =>
          setError(
            file.revision
              ? '保存失败。文件可能已更改，请保留草稿，重新打开后核对。'
              : '无法新建，请检查名称是否已存在和目录权限。',
          ),
      },
    );
  }
  function dismiss() {
    if (!op.isPending) {
      if (dirty) discard(true);
      else close();
    }
  }
  return (
    <Modal
      open
      onClose={dismiss}
      title={file.name || '新建文件'}
      subtitle={absolute(dir, root)}
      className="[--sm-modal-width:940px] [&_h2]:break-all"
      footer={
        confirm ? (
          <>
            <span className="mr-auto text-xs">放弃未保存的修改？</span>
            <Button variant="ghost" onClick={() => discard(false)}>
              继续编辑
            </Button>
            <Button variant="danger-outline" onClick={close}>
              放弃
            </Button>
          </>
        ) : (
          <>
            {file.name ? (
              <Button variant="ghost" onClick={() => download(file.name, file.payload)}>
                下载原文件
              </Button>
            ) : null}
            <Button variant="secondary" disabled={op.isPending} onClick={dismiss}>
              关闭
            </Button>
            {initial.text !== undefined && !file.readOnly ? (
              <Button disabled={op.isPending || !dirty || !name || size > 262144} onClick={save}>
                {op.isPending ? '保存中…' : '保存'}
              </Button>
            ) : null}
          </>
        )
      }
    >
      {!file.name ? (
        <label className="mb-3 block text-xs">
          文件名
          <input
            className={`${field} mt-1.5 w-full`}
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="例如 config.json"
          />
        </label>
      ) : null}
      {initial.text !== undefined ? (
        <>
          <div className={`mb-2 flex items-center gap-2 ${muted}`}>
            <span>UTF-8 · {bytes(size)} / 256 KiB</span>
            {dirty ? <span className="text-[var(--sm-tint-indigo-fg)]">未保存</span> : null}
            <span className="ml-auto">{file.readOnly ? '只读' : '⌘ / Ctrl + S 保存'}</span>
            {file.name && !file.readOnly ? (
              <Button
                variant="ghost"
                size="sm"
                disabled={!dirty && !compare}
                onClick={() => setCompare(!compare)}
              >
                {compare ? '继续编辑' : '核对修改'}
              </Button>
            ) : null}
          </div>
          {compare ? (
            changes ? (
              <DiffViewer lines={changes} className="max-h-[51dvh] overflow-auto" />
            ) : (
              <p>差异过多，请返回编辑器核对。</p>
            )
          ) : (
            <div className="sm-input-shell flex h-[50dvh] overflow-hidden rounded-lg border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] font-mono text-[13px] leading-6">
              <pre
                aria-hidden="true"
                ref={numbers}
                className="shrink-0 select-none overflow-hidden border-r border-[var(--sm-hairline)] px-3 py-3 text-right text-[var(--sm-text-muted)]"
              >
                {lines}
              </pre>
              <textarea
                readOnly={file.readOnly}
                spellCheck={false}
                wrap="off"
                aria-label="文件内容"
                value={text}
                onScroll={(e) => {
                  if (numbers.current) numbers.current.scrollTop = e.currentTarget.scrollTop;
                }}
                onChange={(e) => {
                  setText(e.target.value);
                  setError('');
                }}
                className="min-w-0 flex-1 resize-none px-3 py-3 font-mono leading-6"
                onKeyDown={(e) => {
                  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
                    e.preventDefault();
                    save();
                  }
                  if (!file.readOnly && e.key === 'Tab' && !e.shiftKey) {
                    e.preventDefault();
                    const el = e.currentTarget;
                    el.setRangeText('  ', el.selectionStart, el.selectionEnd, 'end');
                    setText(el.value);
                  }
                }}
              />
            </div>
          )}
        </>
      ) : initial.src ? (
        <img alt={name} src={initial.src} className="mx-auto max-h-[60dvh] object-contain" />
      ) : (
        <p className={muted}>在线编辑支持 256 KiB 以内的 UTF-8 文本。此文件可下载后查看。</p>
      )}
      {error ? (
        <p role="alert" className="mt-2 text-xs text-[var(--sm-tint-coral-fg)]">
          {error}
        </p>
      ) : null}
    </Modal>
  );
}
