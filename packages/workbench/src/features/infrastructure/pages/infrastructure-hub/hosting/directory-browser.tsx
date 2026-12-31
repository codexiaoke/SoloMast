import type { DeviceHost } from '@solomast/api-client';
import { useState } from 'react';
import {
  ArrowLeftIcon,
  ChevronIcon,
  FolderIcon,
} from '../../../../../shared/components/icons/glyphs';
import { Button, IconButton } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { useDeviceDirectory } from '../../../../devices';
import { field, muted } from '../apps/store';
import { warn } from './fields';

const webRoot = '/var/www';
const serviceRoot = '/srv/solomast';

// Match webspec.sourceDir before requesting a path supplied by the input or a device.
function usable(path: string) {
  return (
    path.length <= 384 &&
    path
      .split('/')
      .slice(1)
      .every((part) => /^[a-zA-Z0-9_-][a-zA-Z0-9_.-]*$/.test(part))
  );
}

export interface DirectorySelection {
  title: string;
  initial: string;
  close: () => void;
  choose: (path: string) => void;
}

export function DirectoryBrowser({
  device,
  title,
  initial,
  close,
  choose,
}: DirectorySelection & { device: DeviceHost }) {
  const full = device.hostingMode === 'full';
  const roots = full ? [webRoot, serviceRoot] : [serviceRoot];
  const [dir, setDir] = useState(() => {
    const path = initial.replace(/\/+$/, '');
    return usable(path) && roots.some((r) => path === r || path.startsWith(`${r}/`))
      ? path
      : full
        ? webRoot
        : serviceRoot;
  });
  const [filter, setFilter] = useState('');
  const root = dir.startsWith(webRoot) ? webRoot : serviceRoot;
  // Restricted devices accept paths relative to /srv/solomast, while drafts store absolute paths.
  const listing = useDeviceDirectory(device, full ? dir : dir.slice(serviceRoot.length + 1));
  const children =
    listing.data?.rows.filter(
      (row) =>
        row.value === 'dir' &&
        row.allowed &&
        !row.name.includes('/') &&
        usable(`${dir}/${row.name}`),
    ) ?? [];
  const folders = children.filter((row) =>
    row.name.toLowerCase().includes(filter.trim().toLowerCase()),
  );
  const go = (path: string) => {
    setDir(path);
    setFilter('');
  };
  const base = dir === root;
  return (
    <Modal
      open
      title={title}
      subtitle={device.host || device.id}
      onClose={close}
      className="[--sm-modal-width:540px]"
      footer={
        <>
          <Button variant="ghost" onClick={close}>
            取消
          </Button>
          <Button
            disabled={base || !listing.isSuccess || listing.isFetching}
            onClick={() => choose(dir)}
          >
            选择当前目录
          </Button>
        </>
      }
    >
      <div className="space-y-3 text-[13px]">
        <div className="flex flex-wrap items-center justify-between gap-2">
          {full ? (
            <SegmentedControl
              ariaLabel="起始目录"
              options={roots.map((id) => ({ id, label: id }))}
              value={root}
              onChange={go}
            />
          ) : (
            <span className={muted}>仅可浏览受限目录</span>
          )}
          <Button
            size="sm"
            variant="ghost"
            disabled={listing.isFetching}
            onClick={() => void listing.refetch()}
          >
            刷新
          </Button>
        </div>
        <div className="flex items-center gap-2">
          <IconButton
            label="上一级"
            disabled={base}
            onClick={() => go(dir.slice(0, dir.lastIndexOf('/')))}
          >
            <ArrowLeftIcon size={15} />
          </IconButton>
          <span className="sm-mono min-w-0 break-all" aria-live="polite">
            {dir}
          </span>
        </div>
        {(children.length > 8 || !!filter) && (
          <input
            className={field}
            type="search"
            aria-label="筛选子目录"
            placeholder="筛选当前目录下的文件夹"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') e.preventDefault();
            }}
          />
        )}
        <div
          className="h-56 overflow-y-auto rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-1"
          key={dir}
        >
          {listing.isError ? (
            <p role="alert" className={`${warn} p-4`}>
              无法读取目录。请检查目录是否存在及访问权限，或直接填写路径。
            </p>
          ) : listing.isPending || !folders.length ? (
            <p role="status" className={`${muted} p-4 text-center`}>
              {listing.isPending
                ? '正在读取目录…'
                : filter
                  ? '没有匹配的子目录'
                  : '没有可浏览的子目录'}
            </p>
          ) : (
            folders.map((row) => (
              <button
                key={row.name}
                type="button"
                onClick={() => go(`${dir}/${row.name}`)}
                className="flex w-full items-center gap-2 rounded-[var(--sm-radius-md)] px-3 py-2 text-left hover:bg-[var(--sm-bg-hover)]"
              >
                <FolderIcon size={16} className="shrink-0 text-[var(--sm-tint-indigo-fg)]" />
                <span className="min-w-0 flex-1 truncate">{row.name}</span>
                <ChevronIcon className="shrink-0 text-[var(--sm-text-muted)]" />
              </button>
            ))
          )}
        </div>
        {base && <p className={muted}>请进入要使用的子目录。</p>}
      </div>
    </Modal>
  );
}
