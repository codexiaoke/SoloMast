import type { DocumentDetail, DocumentHeader } from '@solomast/api-client';
export type ReaderSearch = {
  doc?: string;
  version?: number;
  line?: number;
  tab?: 'reviews' | 'work' | 'history' | 'diff';
};
export type OpenDocument = (search: ReaderSearch) => void;
export const states = {
  draft: { label: '草稿', tone: 'neutral' },
  discussion: { label: '待讨论', tone: 'warn' },
  review: { label: '评审中', tone: 'accent' },
  confirmed: { label: '已确认', tone: 'ok' },
  archived: { label: '已废弃', tone: 'neutral' },
} as const;
export const reviewStates = {
  open: '待讨论',
  accepted: '已采纳',
  declined: '未采纳',
  deferred: '暂缓',
};
const groups = [
  '产品需求',
  '技术设计',
  '数据库设计',
  '接口文档',
  'UI 设计',
  '开发计划',
  '测试文档',
  '部署运维',
  '其他文档',
];

export function directory(items: DocumentHeader[]) {
  const categories = new Map<string, DocumentHeader[]>();
  for (const row of items) {
    const key = row.status === 'archived' ? '已废弃' : row.category;
    if (!categories.has(key)) categories.set(key, []);
    categories.get(key)?.push(row);
  }
  const order = (key: string) =>
    key === '已废弃' ? 100 : groups.includes(key) ? groups.indexOf(key) : groups.length;
  return [...categories]
    .sort(([a], [b]) => order(a) - order(b) || a.localeCompare(b, 'zh-CN'))
    .map(([label, docs]) => ({
      label,
      docs: docs.sort(
        (a, b) => a.title.localeCompare(b.title, 'zh-CN') || a.path.localeCompare(b.path),
      ),
    }));
}

export function headings(markdown: string) {
  const list: { label: string; level: number; line: number }[] = [];
  let fence = '';
  for (const [index, source] of markdown.split('\n').entries()) {
    const line = source.trim();
    if (fence) {
      if (line.startsWith(fence) && !line.replaceAll(fence[0] ?? '', '')) fence = '';
      continue;
    }
    const start = line.match(/^(`{3,}|~{3,})/);
    if (start?.[1]) {
      fence = start[1];
      continue;
    }
    const match = source.match(/^ {0,3}(#{1,6})\s+(.+)/);
    if (match?.[1] && match[2])
      list.push({
        label: match[2].replace(/\s+#+\s*$/, '').trim(),
        level: match[1].length,
        line: index + 1,
      });
  }
  return list;
}

export function linkedTasks(doc: DocumentDetail) {
  return [...new Set([...doc.info.workItemIds, ...doc.sections.flatMap((s) => s.workItemIds)])];
}

export function documentTarget(href: string, doc: DocumentHeader, items: DocumentHeader[]) {
  if (!href || /^[/?#]/.test(href) || href.includes('\\') || href.includes(':')) return;
  try {
    const path = decodeURIComponent(
      new URL(href, `https://docs.invalid/${doc.path}`).pathname.slice(1),
    );
    return items.find((item) => item.repository === doc.repository && item.path === path);
  } catch {
    return;
  }
}

export function dateLabel(iso: string) {
  return new Date(iso).toLocaleString('zh-CN', { dateStyle: 'medium', timeStyle: 'short' });
}
