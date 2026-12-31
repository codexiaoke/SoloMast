import type { DeviceAction, DeviceRow } from '@solomast/api-client';
import { useRef, useState } from 'react';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { useDeviceAction, useInspect } from '../../api/registry';
import type { Draft } from './file-editor';
import {
  absolute,
  copyName,
  download,
  encode,
  type FileCommand,
  type Item,
  join,
  parent,
  type Sort,
  sizeLimit,
  sortedRows,
  type Task,
  validName,
} from './file-model';

export function useFiles(id: string, base: string, root: string) {
  const [history, navigate] = useState({ paths: [base], index: 0 });
  const dir = history.paths[history.index] ?? base;
  const [search, filter] = useState('');
  const [order, orderBy] = useState<Sort>('name');
  const [descending, reverse] = useState(false);
  const [names, mark] = useState<string[]>([]);
  const [draft, edit] = useState<Draft>();
  const [task, dialog] = useState<Task>();
  const [clipboard, clip] = useState<{ items: Item[]; cut: boolean }>();
  const [progress, setProgress] = useState('');
  const [error, fail] = useState('');
  const lock = useRef(false);
  const listing = useInspect(id, 'files', dir);
  const op = useDeviceAction(id);
  const toast = useToastStore((s) => s.show);
  const rows = sortedRows(listing.data?.rows ?? [], search, order, descending);
  const selected = rows.filter((r) => r.allowed && names.includes(r.name));
  function go(path: string, index?: number) {
    if (lock.current) return;
    if (index !== undefined) navigate({ ...history, index });
    else if (path !== dir) {
      const paths = [...history.paths.slice(0, history.index + 1), path].slice(-60);
      navigate({ paths, index: paths.length - 1 });
    }
    mark([]);
    filter('');
    fail('');
  }
  function sort(key: Sort) {
    orderBy(key);
    reverse(key === order && !descending);
  }
  async function batch<T>(
    items: T[],
    work: (item: T) => Promise<void>,
    reason: string,
    complete?: () => void,
  ) {
    if (lock.current || !items.length) return;
    lock.current = true;
    fail('');
    let done = 0;
    try {
      for (const item of items) {
        setProgress(`处理中 ${done + 1} / ${items.length}`);
        await work(item);
        done++;
      }
      complete?.();
    } catch {
      fail((items.length > 1 ? `已完成 ${done} / ${items.length} 项。` : '') + reason);
    } finally {
      setProgress('');
      lock.current = false;
    }
  }
  function run(cmd: FileCommand, items: DeviceRow[]) {
    const first = items[0];
    if (!first || lock.current) return;
    if (cmd === 'open' && first.value === 'dir') {
      go(join(dir, first.name));
      return;
    }
    if (cmd === 'path') {
      void navigator.clipboard.writeText(absolute(join(dir, first.name), root)).then(
        () => toast('路径已复制'),
        () => fail('请允许浏览器写入剪贴板。'),
      );
      return;
    }
    const picked: Item[] = [];
    void batch(
      items,
      async (row) => {
        const target = join(dir, row.name);
        const needsContent = cmd === 'open' || cmd === 'download';
        const result =
          row.value === 'dir'
            ? undefined
            : await op.mutateAsync({ action: needsContent ? 'download' : 'fileRevision', target });
        if (result && (!result.revision || (needsContent && result.payload === undefined)))
          throw new Error('Missing file');
        picked.push({ row, target, revision: result?.revision ?? '' });
        if (cmd === 'download') download(row.name, result?.payload ?? '');
        if (cmd === 'open')
          edit({
            name: row.name,
            readOnly: !!row.readOnly,
            payload: result?.payload ?? '',
            revision: result?.revision ?? '',
          });
      },
      '无法读取，请刷新目录并检查文件大小或设备版本。',
      () => {
        if (cmd === 'copy' || cmd === 'cut') {
          clip({ items: picked, cut: cmd === 'cut' });
          mark([]);
        }
        if (cmd === 'rename' || cmd === 'delete') dialog({ kind: cmd, items: picked });
      },
    );
  }
  function success() {
    mark([]);
    dialog(undefined);
    toast('操作完成');
  }
  function submit(name: string) {
    if (!task) return;
    if (task.kind !== 'delete' && !validName(name)) {
      fail('名称不能为空，不能包含路径或超过 255 字节。');
      return;
    }
    const actions: DeviceAction[] =
      task.kind === 'mkdir'
        ? [{ action: 'mkdir', target: join(dir, name) }]
        : task.items.map((item) => ({
            action: task.kind === 'delete' ? 'remove' : 'move',
            target: item.target,
            revision: item.revision,
            destination: task.kind === 'rename' ? join(dir, name) : undefined,
          }));
    void batch(
      actions,
      async (body) => {
        await op.mutateAsync(body);
        if (task.kind === 'delete')
          dialog({
            kind: 'delete',
            items: task.items.slice(actions.indexOf(body) + 1),
          });
      },
      task.kind === 'delete'
        ? '删除失败。目录必须为空，文件不能已被修改。'
        : '无法完成，请检查名称是否重复或文件已被修改。',
      success,
    );
  }
  function paste() {
    if (!clipboard) return;
    const existing = new Set(listing.data?.rows.map((r) => r.name));
    void batch(
      clipboard.items,
      async (item) => {
        const same = parent(item.target) === dir;
        const name = same && !clipboard.cut ? copyName(item.row.name, existing) : item.row.name;
        if (existing.has(name)) throw new Error('Conflict');
        const destination = join(dir, name);
        await op.mutateAsync({
          action: clipboard.cut ? 'move' : 'copy',
          target: item.target,
          revision: item.revision,
          destination,
        });
        existing.add(name);
        clip((prev) => prev && { ...prev, items: prev.items.filter((i) => i !== item) });
      },
      '粘贴已停止。请检查同名项、文件版本，或是否移动到了自身目录。',
      () => {
        clip(undefined);
        success();
      },
    );
  }
  function upload(files: File[]) {
    const tooBig = files.find((f) => f.size > sizeLimit || !validName(f.name));
    if (tooBig) {
      fail(`${tooBig.name} 无法上传，请检查文件名和 1 MiB 大小限制。`);
      return;
    }
    void batch(
      files,
      async (file) => {
        const payload = encode(new Uint8Array(await file.arrayBuffer()));
        await op.mutateAsync({ action: 'upload', target: join(dir, file.name), payload });
      },
      '上传已停止，请检查同名文件和目录权限。',
      success,
    );
  }
  return {
    root,
    dir,
    history,
    go,
    sort,
    order,
    descending,
    search,
    setSearch: (v: string) => {
      filter(v);
      mark([]);
    },
    rows,
    selected,
    select: (items: DeviceRow[]) => mark(items.map((i) => i.name)),
    listing,
    run,
    task,
    dialog: (next?: Task) => {
      fail('');
      dialog(next);
    },
    draft,
    edit,
    submit,
    clipboard,
    clip,
    paste,
    upload,
    progress,
    error,
    fail,
  };
}
