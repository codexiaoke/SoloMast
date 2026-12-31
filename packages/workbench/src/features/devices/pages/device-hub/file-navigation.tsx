import { useState } from 'react';
import { ArrowLeftIcon, ChevronIcon, FolderIcon } from '../../../../shared/components/icons/glyphs';
import { IconButton } from '../../../../shared/components/ui/button';
import { useInspect } from '../../api/registry';
import { field, muted } from './display';
import { absolute, join, parent, parseLocation } from './file-model';
import { Tool } from './tools';

type Location = { root: string; dir: string; go: (path: string) => void };
export function LocationBar({
  root: grantedRoot,
  dir,
  go,
  back,
  forward,
  refresh,
  busy,
}: {
  back?: (() => void) | undefined;
  forward?: (() => void) | undefined;
  refresh: () => void;
  busy: boolean;
} & Location) {
  const [input, edit] = useState<string>();
  const [invalid, error] = useState(false);
  const full = dir.startsWith('/');
  const root = full ? '/' : grantedRoot;
  const atRoot = !dir || dir === '/';
  const parts = dir.split('/').filter(Boolean);
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-0.5">
      <IconButton label="后退" disabled={!back} onClick={back}>
        <ArrowLeftIcon />
      </IconButton>
      <IconButton label="前进" disabled={!forward} onClick={forward}>
        <ArrowLeftIcon className="rotate-180" />
      </IconButton>
      <Tool
        icon="up"
        label="上一级"
        title={!atRoot ? '上一级' : full ? '已到服务器根目录' : '已到授权目录，无法访问上级'}
        disabled={atRoot}
        onClick={() => go(parent(dir))}
      />
      <Tool icon="refresh" label="刷新目录" disabled={busy} onClick={refresh} />
      {input === undefined ? (
        <div className="ml-1 flex min-w-0 flex-1 items-center overflow-x-auto rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-1.5">
          <span className={`hidden shrink-0 pl-1 sm:inline ${muted}`}>
            {full ? '服务器' : '授权目录'}
          </span>
          {[root, ...parts].map((part, i) => (
            <span key={parts.slice(0, i).join('/')} className="flex shrink-0 items-center">
              {i > 0 ? <ChevronIcon size={12} className={muted} /> : null}
              <button
                type="button"
                className="cursor-pointer whitespace-nowrap px-1.5 py-1.5 text-xs hover:underline"
                onClick={() => go((full ? '/' : '') + parts.slice(0, i).join('/'))}
              >
                {part}
              </button>
            </span>
          ))}
          <button
            type="button"
            className="min-w-4 flex-1 self-stretch cursor-text"
            aria-label="输入目录路径"
            onClick={() => edit(absolute(dir, root))}
          />
          <Tool
            label="编辑路径"
            icon="rename"
            className="shrink-0"
            onClick={() => edit(absolute(dir, root))}
          />
        </div>
      ) : (
        <input
          ref={(el) => {
            if (el && document.activeElement !== el) el.focus();
          }}
          className={`ml-1 min-w-0 flex-1 font-mono ${field}`}
          aria-label="目录路径"
          aria-invalid={invalid}
          value={input}
          onChange={(e) => {
            edit(e.target.value);
            error(false);
          }}
          onBlur={() => {
            edit(undefined);
            error(false);
          }}
          onKeyDown={(e) => {
            if (e.key === 'Escape') {
              edit(undefined);
              error(false);
            }
            if (e.key === 'Enter') {
              const path = parseLocation(input, full, root);
              if (path === null) {
                error(true);
                return;
              }
              go(path);
              edit(undefined);
            }
          }}
        />
      )}
      {invalid ? (
        <p role="alert" className="basis-full pt-1 text-xs text-[var(--sm-tint-coral-fg)]">
          请输入 {root} 内的有效目录路径。
        </p>
      ) : null}
    </div>
  );
}
export function FolderTree({
  root,
  id,
  dir,
  go,
  path = dir.startsWith('/') ? '/' : '',
  level = 0,
}: { id: string; path?: string; level?: number } & Location) {
  const current = dir === path;
  const ancestor = !path || path === '/' || dir.startsWith(`${path}/`);
  const [expanded, setExpanded] = useState<boolean>();
  const open = expanded ?? (ancestor || current);
  const listing = useInspect(id, 'files', path, open);
  const folders = listing.data?.rows.filter((r) => r.value === 'dir' && r.allowed);
  return (
    <>
      <div
        className={
          'flex items-center rounded-md pr-1 ' +
          (current
            ? 'bg-[var(--sm-tint-indigo-bg)] text-[var(--sm-tint-indigo-fg)]'
            : 'hover:bg-[var(--sm-bg-hover)]')
        }
        style={{ paddingLeft: Math.min(level, 10) * 14 }}
      >
        <button
          type="button"
          className="grid h-8 w-5 shrink-0 cursor-pointer place-items-center"
          aria-label={(open ? '折叠 ' : '展开 ') + absolute(path, root)}
          aria-expanded={open}
          onClick={() => setExpanded(!open)}
        >
          <ChevronIcon size={12} direction={open ? 'down' : 'right'} />
        </button>
        <button
          type="button"
          onClick={() => {
            go(path);
            setExpanded(true);
          }}
          title={absolute(path, root)}
          className="flex min-w-0 flex-1 cursor-pointer items-center gap-1.5 py-1.5 text-left text-[12.5px]"
        >
          <FolderIcon className="shrink-0 text-[var(--sm-tint-indigo-fg)]" />
          <span className="truncate">
            {path === '/' ? '根目录 /' : (path || root).split('/').pop()}
          </span>
        </button>
      </div>
      {open && listing.isError ? (
        <button type="button" className={`${muted} ml-5`} onClick={() => void listing.refetch()}>
          读取失败，重试
        </button>
      ) : null}
      {open
        ? folders?.map((r) => (
            <FolderTree
              root={root}
              id={id}
              key={r.name}
              dir={dir}
              go={go}
              path={join(path, r.name)}
              level={level + 1}
            />
          ))
        : null}
    </>
  );
}
