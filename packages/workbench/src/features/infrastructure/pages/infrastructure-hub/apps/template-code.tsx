import { lazy, Suspense } from 'react';
import { isMap, isScalar, parseDocument, type YAMLMap } from 'yaml';

const CodeEditor = lazy(() => import('./code-editor'));

export type CodeIssue = { offset: number; message: string };
export interface CodeProps {
  value: string;
  change?: (text: string) => void;
  label: string;
  json?: boolean;
  filename?: string;
  issue?: CodeIssue;
  placeholder?: string;
  disabled?: boolean;
}

export function TemplateCode(props: CodeProps) {
  return (
    <Suspense
      fallback={<p className="py-10 text-center text-[var(--sm-text-muted)]">正在加载编辑器…</p>}
    >
      <CodeEditor {...props} />
    </Suspense>
  );
}

export function jsonIssue(text: string): CodeIssue | undefined {
  if (!text) return;
  try {
    JSON.parse(text);
  } catch (error) {
    const pos = error instanceof Error && error.message.match(/position (\d+)/);
    return { offset: pos ? Number(pos[1]) : 0, message: 'JSON 格式有误，请检查引号、逗号和括号。' };
  }
}

export interface ComposeService {
  name: string;
  node: YAMLMap;
}

export function readCompose(text: string): { services: ComposeService[]; issue?: CodeIssue } {
  const fail = (message: string, offset = 0) => ({ services: [], issue: { message, offset } });
  if (text.length > 65536 || new TextEncoder().encode(text).length > 65536)
    return fail('配置不能超过 64 KiB。');
  const doc = parseDocument(text, { prettyErrors: false, schema: 'failsafe' });
  const problem = doc.errors[0];
  if (problem) {
    const messages: Record<string, string> = {
      DUPLICATE_KEY: '字段重复，请保留一个同名字段。',
      TAB_AS_INDENT: '请用空格缩进。',
      MULTIPLE_DOCS: '仅支持一个 Compose 文档。',
      BAD_INDENT: '请检查当前行的缩进。',
      MISSING_CHAR: '请检查引号、冒号或括号是否完整。',
    };
    return fail(
      messages[problem.code] ?? 'YAML 语法有误，请检查缩进、引号和括号。',
      problem.pos[0],
    );
  }
  const root = doc.get('services', true);
  if (!isMap(root) || !root.items.length) return fail('请在 services 下定义至少一个服务。');
  const services: ComposeService[] = [];
  for (const { key, value } of root.items) {
    if (!isScalar(key) || !isMap(value)) return fail('请检查服务名称和缩进。', root.range?.[0]);
    if (!isScalar(value.get('image', true))) return fail('请为服务指定 image。', value.range?.[0]);
    services.push({ name: String(key.value), node: value });
  }
  return { services };
}

// Only a pure image update can be merged when added settings shift the line numbers.
export function mergeImages(original: string, local: string, next: string) {
  function images(text: string) {
    const values = new Map<string, { from: number; to: number; raw: string }>();
    for (const { name, node } of readCompose(text).services) {
      const image = node.get('image', true);
      if (!isScalar(image) || !image.range) continue;
      const [from, to] = image.range;
      values.set(name, { from, to, raw: text.slice(from, to) });
    }
    return values;
  }
  const target = images(next);
  const edited = images(local);
  const patches = [];
  let check = original;
  for (const [name, old] of [...images(original)].reverse()) {
    const update = target.get(name);
    if (!update || update.raw === old.raw) continue;
    const mine = edited.get(name);
    if (!mine || (mine.raw !== old.raw && mine.raw !== update.raw)) return null;
    check = check.slice(0, old.from) + update.raw + check.slice(old.to);
    patches.push({ ...mine, raw: update.raw });
  }
  if (check !== next) return null;
  let merged = local;
  for (const { from, to, raw } of patches.sort((a, b) => b.from - a.from)) {
    merged = merged.slice(0, from) + raw + merged.slice(to);
  }
  return merged;
}
