import type { DeviceRow } from '@solomast/api-client';
export const restrictedRoot = '/srv/solomast';
export const join = (dir: string, name: string) =>
  dir === '/' ? `/${name}` : dir ? `${dir}/${name}` : name;
export const parent = (dir: string) =>
  dir.split('/').slice(0, -1).join('/') || (dir.startsWith('/') ? '/' : '');
export const absolute = (dir: string) =>
  dir.startsWith('/') ? dir : dir ? join(restrictedRoot, dir) : restrictedRoot;
export const sizeLimit = 1024 * 1024;
export type Sort = 'name' | 'detail' | 'extra';
export function validName(name: string) {
  return (
    !!name.trim() &&
    name !== '.' &&
    name !== '..' &&
    !/[/\\\r\n]/.test(name) &&
    !name.includes(String.fromCharCode(0)) &&
    new TextEncoder().encode(name).length <= 255
  );
}
export function parseLocation(value: string, full: boolean) {
  const path = value.replace(/\/+$/, '');
  if (full) {
    if (value === '/') return '/';
    const rel = path.replace(/^\//, '');
    return rel.split('/').every(validName) ? join('/', rel) : null;
  }
  const root = restrictedRoot;
  if (path === root) return '';
  const rel = path.startsWith(`${root}/`) ? path.slice(root.length + 1) : path;
  return rel.split('/').every(validName) ? rel : null;
}
export function sortedRows(rows: DeviceRow[], search: string, key: Sort, descending: boolean) {
  const query = search.trim().toLowerCase();
  return rows
    .filter((row) => row.name.toLowerCase().includes(query))
    .sort((a, b) => {
      if (a.value !== b.value) return a.value === 'dir' ? -1 : 1;
      const result =
        key === 'detail'
          ? Number(a.detail) - Number(b.detail)
          : a[key].localeCompare(b[key], 'zh-CN', { numeric: true });
      return (descending ? -1 : 1) * result;
    });
}
export function copyName(name: string, existing: Set<string>) {
  const index = name.lastIndexOf('.');
  const base = index <= 0 ? name : name.slice(0, index);
  const ext = index <= 0 ? '' : name.slice(index);
  let count = 1;
  while (true) {
    const dest = `${base} 副本${count === 1 ? '' : ` ${count}`}${ext}`;
    if (!existing.has(dest)) return dest;
    count++;
  }
}
export function decode(payload: string) {
  return Uint8Array.from(atob(payload), (c) => c.charCodeAt(0));
}
export function encode(data: Uint8Array) {
  let str = '';
  for (let i = 0; i < data.length; i += 8192)
    str += String.fromCharCode(...data.subarray(i, i + 8192));
  return btoa(str);
}
export function download(name: string, payload: string) {
  const href = URL.createObjectURL(
    new Blob([decode(payload)], { type: 'application/octet-stream' }),
  );
  const a = document.createElement('a');
  a.download = name;
  a.href = href;
  a.click();
  window.setTimeout(() => URL.revokeObjectURL(href), 10000);
}
export type Item = { row: DeviceRow; target: string; revision: string };
export type FileCommand = 'open' | 'copy' | 'cut' | 'rename' | 'delete' | 'download' | 'path';
export type Task = { kind: 'delete' | 'rename'; items: Item[] } | { kind: 'mkdir' };
