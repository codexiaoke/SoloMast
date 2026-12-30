import type { DeviceRow } from '@solomast/api-client';
import { useEffect, useState } from 'react';
import { FileTextIcon, FolderIcon } from '../../../../shared/components/icons/glyphs';
import { bytes, muted } from './display';
import { type FileCommand, type Sort, sizeLimit } from './file-model';
import { Glyph, Tool } from './tools';

type Menu = { row: DeviceRow; x: number; y: number };
type Props = {
  rows: DeviceRow[];
  order: Sort;
  descending: boolean;
  sort: (key: Sort) => void;
  selected: DeviceRow[];
  select: (items: DeviceRow[]) => void;
  run: (cmd: FileCommand, items: DeviceRow[]) => void;
};
const grid =
  'grid grid-cols-[28px_minmax(0,1fr)_76px_36px] items-center gap-1 px-3 md:grid-cols-[28px_minmax(0,1fr)_88px_132px_36px] xl:grid-cols-[28px_minmax(0,1fr)_88px_110px_148px_36px]';
export function FileList({ rows, selected, select, sort, order, descending, run }: Props) {
  const [menu, setMenu] = useState<Menu>();
  const enabled = rows.filter((row) => row.allowed);
  const all = enabled.length > 0 && enabled.length === selected.length;
  const [anchor, setAnchor] = useState<string>();
  // Close the floating row menu when its anchor moves or focus leaves the list.
  useEffect(() => {
    if (!menu) return;
    const close = () => setMenu(undefined);
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') close();
    };
    window.addEventListener('keydown', onKey);
    window.addEventListener('resize', close);
    return () => {
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('resize', close);
    };
  }, [menu]);
  function toggle(row: DeviceRow, shift: boolean) {
    const from = enabled.findIndex((r) => r.name === anchor);
    const to = enabled.indexOf(row);
    if (shift && from >= 0) select(enabled.slice(Math.min(from, to), Math.max(from, to) + 1));
    else {
      select(selected.includes(row) ? selected.filter((r) => r !== row) : [...selected, row]);
      setAnchor(row.name);
    }
  }
  function heading(key: Sort, label: string, style = '') {
    return (
      <button
        type="button"
        className={`cursor-pointer text-left hover:text-[var(--sm-text)] ${style}`}
        onClick={() => sort(key)}
      >
        {label}
        {order === key ? (descending ? ' ↓' : ' ↑') : ''}
      </button>
    );
  }
  const action = (kind: FileCommand, label: string, icon: Parameters<typeof Glyph>[0]['name']) =>
    menu && !(menu.row.readOnly && ['rename', 'cut', 'delete'].includes(kind)) ? (
      <button
        type="button"
        className={
          'flex w-full cursor-pointer items-center gap-2.5 rounded-md px-3 py-2 text-left text-[12.5px] hover:bg-[var(--sm-bg-hover)] ' +
          (kind === 'delete' ? 'text-[var(--sm-tint-coral-fg)]' : '')
        }
        onClick={() => {
          setMenu(undefined);
          run(kind, [menu.row]);
        }}
      >
        <Glyph name={icon} />
        {label}
      </button>
    ) : null;
  return (
    <>
      <div
        className={
          grid +
          ' sticky top-0 z-[1] min-h-9 border-b border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] ' +
          muted
        }
      >
        <input
          ref={(el) => {
            if (el) el.indeterminate = selected.length > 0 && !all;
          }}
          type="checkbox"
          aria-label="全选当前列表"
          checked={all}
          disabled={!enabled.length}
          onChange={() => select(all ? [] : enabled)}
        />
        {heading('name', '名称')}
        {heading('detail', '大小')}
        <span className="hidden xl:block">权限</span>
        {heading('extra', '修改时间', 'hidden md:block')}
      </div>
      {rows.map((row) => {
        const isDir = row.value === 'dir';
        const checked = selected.includes(row);
        return (
          <fieldset
            key={row.name}
            className={
              grid +
              ' group min-h-[42px] border-b border-[var(--sm-hairline)] last:border-none ' +
              (checked ? 'bg-[var(--sm-tint-indigo-bg)]' : 'hover:bg-[var(--sm-bg-hover)]')
            }
            onContextMenu={(e) => {
              if (!row.allowed) return;
              e.preventDefault();
              setMenu({ row, x: e.clientX, y: e.clientY });
            }}
          >
            <input
              type="checkbox"
              aria-label={`选择 ${row.name}`}
              disabled={!row.allowed}
              checked={checked}
              onChange={(e) => toggle(row, (e.nativeEvent as MouseEvent).shiftKey)}
            />
            <button
              type="button"
              title={
                row.allowed
                  ? row.name
                  : !isDir && Number(row.detail) > sizeLimit
                    ? '超过 1 MiB，仅可查看属性'
                    : '当前账户无权读取'
              }
              className="flex min-w-0 cursor-pointer items-center gap-2.5 py-2.5 text-left hover:underline disabled:opacity-50"
              disabled={!row.allowed}
              onClick={() => run('open', [row])}
            >
              {isDir ? (
                <FolderIcon
                  size={17}
                  className="shrink-0 fill-[var(--sm-tint-indigo-bg)] text-[var(--sm-tint-indigo-fg)]"
                />
              ) : (
                <FileTextIcon size={17} className="shrink-0 text-[var(--sm-text-muted)]" />
              )}
              <span className="truncate">{row.name}</span>
              {!row.allowed ? (
                <span className={`shrink-0 ${muted}`}>
                  {!isDir && Number(row.detail) > sizeLimit ? '超出上限' : '无权限'}
                </span>
              ) : null}
            </button>
            <span className={`${muted} tabular-nums`}>
              {isDir ? '—' : bytes(Number(row.detail))}
            </span>
            <span className={`hidden font-mono xl:block ${muted}`}>{row.permissions || '—'}</span>
            <span className={`hidden tabular-nums md:block ${muted}`}>{row.extra}</span>
            <Tool
              label={`${row.name} 更多操作`}
              icon="more"
              disabled={!row.allowed}
              onClick={(e) => {
                const rect = e.currentTarget.getBoundingClientRect();
                setMenu({ row, x: rect.right - 160, y: rect.bottom });
              }}
            />
          </fieldset>
        );
      })}
      {menu ? (
        <>
          <button
            type="button"
            className="fixed inset-0 z-40 cursor-default"
            aria-label="关闭文件菜单"
            onClick={() => setMenu(undefined)}
          />
          <div
            className="fixed z-50 max-h-[85dvh] w-40 overflow-auto rounded-xl border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] p-1 shadow-xl"
            style={{
              left: Math.max(8, Math.min(menu.x, window.innerWidth - 172)),
              top: Math.max(8, Math.min(menu.y, window.innerHeight - 280)),
            }}
          >
            {action('open', menu.row.value === 'dir' ? '打开目录' : '打开文件', 'file')}
            {action('rename', '重命名', 'rename')}
            {menu.row.value === 'file' ? action('download', '下载', 'download') : null}
            {menu.row.value === 'file' ? action('copy', '复制', 'copy') : null}
            {action('cut', '剪切', 'cut')}
            {action('path', '复制路径', 'tree')}
            {!menu.row.readOnly ? (
              <div className="my-1 border-b border-[var(--sm-hairline)]" />
            ) : null}
            {action('delete', '删除', 'trash')}
          </div>
        </>
      ) : null}
    </>
  );
}
