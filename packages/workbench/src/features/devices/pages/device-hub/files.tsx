import { useRef, useState } from 'react';
import { FolderIcon, SearchIcon } from '../../../../shared/components/icons/glyphs';
import { Button } from '../../../../shared/components/ui/button';
import { SurfaceCard } from '../../../../shared/components/ui/surface-card';
import { bytes, field, line, muted } from './display';
import { ConfirmFile } from './file-dialog';
import { FileEditor } from './file-editor';
import { FileList } from './file-list';
import { absolute, restrictedRoot } from './file-model';
import { FolderTree, LocationBar } from './file-navigation';
import { Glyph, Tool } from './tools';
import { useFiles } from './use-files';
export function Files({
  id,
  base,
  root = restrictedRoot,
}: {
  id: string;
  base: string;
  root?: string | undefined;
}) {
  const m = useFiles(id, base, root);
  const { dir, listing, rows, selected, run, history, go, clipboard } = m;
  const file = useRef<HTMLInputElement>(null);
  const [drag, setDrag] = useState(false);
  const [tree, showTree] = useState(true);
  const busy = !!m.progress;
  const readOnly = base === '/' && listing.data?.writable !== true;
  const fixed = readOnly || selected.some((row) => row.readOnly);
  const hasDir = selected.some((row) => row.value === 'dir');
  const travel = (n: number) => {
    const path = history.paths[n];
    return path === undefined ? undefined : () => go(path, n);
  };
  const upload = () => file.current?.click();
  const create = () => m.edit({ name: '', payload: '', revision: '' });
  return (
    <SurfaceCard padded={false} className="relative min-w-0">
      <input
        type="file"
        multiple
        hidden
        ref={file}
        onChange={(e) => {
          m.upload(Array.from(e.target.files ?? []));
          e.target.value = '';
        }}
      />
      <fieldset className="min-w-0" disabled={busy}>
        <div className={`flex flex-wrap items-center gap-2 p-3 ${line}`}>
          <Tool
            icon="tree"
            label={tree ? '收起目录树' : '展开目录树'}
            active={tree}
            className="hidden lg:flex"
            onClick={() => showTree(!tree)}
          />
          <div className="min-w-0 basis-full sm:flex-1">
            <LocationBar
              root={root}
              dir={dir}
              go={go}
              back={travel(history.index - 1)}
              forward={travel(history.index + 1)}
              refresh={() => void listing.refetch()}
              busy={listing.isFetching}
            />
          </div>
          <label
            className={`sm-input-shell flex min-w-0 flex-1 items-center gap-2 sm:max-w-48 ${field}`}
          >
            <SearchIcon size={14} />
            <input
              type="search"
              aria-label="搜索当前目录"
              placeholder="搜索当前目录"
              className="min-w-0 flex-1"
              value={m.search}
              onChange={(e) => m.setSearch(e.target.value)}
            />
          </label>
        </div>
        <div className="flex min-h-[max(320px,46dvh)] sm:min-h-[max(360px,calc(100dvh-332px))]">
          {tree ? (
            <aside className="hidden max-h-[62dvh] w-[19%] min-w-40 shrink-0 overflow-auto border-r border-[var(--sm-hairline)] p-2 lg:block">
              <h3 className={`${muted} px-2 py-2.5`}>目录</h3>
              <FolderTree root={root} id={id} dir={dir} go={go} />
            </aside>
          ) : null}
          <fieldset
            className="flex min-w-0 flex-1 flex-col"
            aria-label="文件列表与上传区域"
            onDragOver={(e) => {
              e.preventDefault();
              if (!readOnly && e.dataTransfer.types.includes('Files')) setDrag(true);
            }}
            onDragLeave={(e) => {
              if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setDrag(false);
            }}
            onDrop={(e) => {
              e.preventDefault();
              setDrag(false);
              if (!readOnly) m.upload(Array.from(e.dataTransfer.files));
            }}
          >
            <div className={`flex min-h-14 flex-wrap items-center gap-1 px-3 py-2 ${line}`}>
              {selected.length ? (
                <>
                  <span className="mr-1">已选 {selected.length} 项</span>
                  <Tool
                    icon="copy"
                    label="复制文件"
                    disabled={hasDir}
                    onClick={() => run('copy', selected)}
                  />
                  <Tool
                    icon="cut"
                    disabled={fixed}
                    label="剪切"
                    onClick={() => run('cut', selected)}
                  />
                  <Tool
                    icon="rename"
                    label="重命名"
                    disabled={fixed || selected.length !== 1}
                    onClick={() => run('rename', selected)}
                  />
                  <Tool
                    icon="download"
                    label="下载"
                    disabled={hasDir}
                    onClick={() => run('download', selected)}
                  />
                  <Tool
                    icon="trash"
                    disabled={fixed}
                    label="删除"
                    onClick={() => run('delete', selected)}
                  />
                  <Button size="sm" variant="ghost" onClick={() => m.select([])}>
                    取消选择
                  </Button>
                </>
              ) : readOnly ? (
                <>
                  <span className={muted}>
                    {listing.isPending
                      ? '正在检查目录权限…'
                      : listing.isError
                        ? '无法读取此目录'
                        : '只读目录 · solomast-device 没有写入权限'}
                  </span>
                  {dir === '/' && listing.isSuccess ? (
                    <Button size="sm" variant="secondary" onClick={() => go(restrictedRoot)}>
                      <FolderIcon size={14} /> 打开 {restrictedRoot}
                    </Button>
                  ) : null}
                </>
              ) : (
                <>
                  <Button size="md" onClick={upload}>
                    <Glyph name="upload" />
                    上传
                  </Button>
                  <Button variant="ghost" onClick={create}>
                    <Glyph name="file" />
                    新建文件
                  </Button>
                  <Button variant="ghost" onClick={() => m.dialog({ kind: 'mkdir' })}>
                    <Glyph name="folder" />
                    新建目录
                  </Button>
                </>
              )}
              {clipboard ? (
                <div className="ml-auto flex items-center gap-1">
                  <Button variant="secondary" size="sm" disabled={readOnly} onClick={m.paste}>
                    <Glyph name="paste" />
                    粘贴 {clipboard.items.length} 项
                  </Button>
                  <Tool icon="close" label="取消粘贴" onClick={() => m.clip(undefined)} />
                </div>
              ) : null}
            </div>
            {m.error && !m.task ? (
              <div
                role="alert"
                className="flex items-center justify-between bg-[var(--sm-tint-coral-bg)] px-3 py-1 text-xs text-[var(--sm-tint-coral-fg)]"
              >
                {m.error}
                <Tool icon="close" label="关闭提示" onClick={() => m.fail('')} />
              </div>
            ) : null}
            <div className="max-h-[max(270px,calc(100dvh-392px))] flex-1 overflow-auto" key={dir}>
              {listing.isError ? (
                <p className="p-6 text-center">
                  无法读取目录，请检查路径、访问权限或目录是否超过 500 项。
                  <Button variant="ghost" onClick={() => void listing.refetch()}>
                    重试
                  </Button>
                </p>
              ) : listing.isPending ? (
                <p className="p-6 text-center">正在读取…</p>
              ) : (
                <>
                  <FileList
                    rows={rows}
                    order={m.order}
                    sort={m.sort}
                    descending={m.descending}
                    selected={selected}
                    select={m.select}
                    run={run}
                  />
                  {!rows.length ? (
                    <div className="flex min-h-64 flex-col items-center justify-center gap-2 text-center">
                      <FolderIcon size={34} className="mb-2 text-[var(--sm-tint-indigo-fg)]" />
                      <strong className="font-medium">
                        {m.search ? '没有匹配的文件' : '此目录为空'}
                      </strong>
                      {m.search ? (
                        <Button variant="ghost" onClick={() => m.setSearch('')}>
                          清除搜索
                        </Button>
                      ) : readOnly ? null : (
                        <p className={muted}>将文件拖到这里上传，单个文件不超过 1 MiB</p>
                      )}
                    </div>
                  ) : null}
                </>
              )}
            </div>
          </fieldset>
        </div>
        <div
          className={
            'flex flex-wrap items-center gap-2 border-t border-[var(--sm-hairline)] px-4 py-2 ' +
            muted
          }
        >
          <span>
            {rows.filter((r) => r.value === 'dir').length} 个目录 ·{' '}
            {rows.filter((r) => r.value === 'file').length} 个文件
          </span>
          <span aria-live="polite">
            {m.progress ||
              (selected.length
                ? bytes(
                    selected.reduce((a, r) => a + (r.value === 'file' ? Number(r.detail) : 0), 0),
                  )
                : null)}
          </span>
          <span className="ml-auto">上传 ≤ 1 MiB · 文本编辑 ≤ 256 KiB</span>
        </div>
      </fieldset>
      {drag ? (
        <div className="pointer-events-none absolute inset-1 z-10 grid place-items-center rounded-lg border-2 border-dashed border-[var(--sm-accent-solid)] bg-[var(--sm-bg-elevated)] opacity-95">
          松开以上传至 {absolute(dir, root)}
        </div>
      ) : null}
      {m.task ? <ConfirmFile model={m} /> : null}
      {m.draft ? (
        <FileEditor root={root} id={id} file={m.draft} dir={dir} close={() => m.edit(undefined)} />
      ) : null}
    </SurfaceCard>
  );
}
