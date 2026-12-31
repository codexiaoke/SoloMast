import type { AppRelease, AppRevision } from '@solomast/api-client';
import { diffLines } from 'diff';
import { useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { CompareWells, DiffViewer } from '../../../../../shared/components/ui/diff-viewer';
import { SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { muted } from './store';
import { type CodeIssue, mergeImages, TemplateCode } from './template-code';

export function Difference({
  title,
  before,
  after,
}: {
  title: string;
  before: string;
  after: string;
}) {
  if (before === after) return <p className={muted}>{title} · 无变化</p>;
  const parts = diffLines(before, after, { timeout: 100, maxEditLength: 2000 });
  if (!parts)
    return (
      <CompareWells
        before={{ eyebrow: '原内容', lines: before.split('\n') }}
        after={{ eyebrow: '新内容', lines: after.split('\n') }}
      />
    );
  return (
    <DiffViewer
      title={title}
      lines={parts.map((p) => ({
        kind: p.added ? 'add' : p.removed ? 'del' : 'ctx',
        text: (p.added ? '+ ' : p.removed ? '− ' : '  ') + p.value.replace(/\n$/, ''),
      }))}
    />
  );
}
export function ComposeEditor({
  current,
  release,
  value,
  change,
  issue,
  disabled,
}: {
  current?: AppRevision;
  release: AppRelease;
  value: string;
  change: (s: string) => void;
  issue?: CodeIssue;
  disabled?: boolean;
}) {
  const [view, setView] = useState('edit');
  const [confirm, setConfirm] = useState(false);
  const upgrade = current && release.version !== current.release.version;
  const options = [
    { id: 'edit', label: '编辑' },
    { id: 'original', label: upgrade ? '目标模板' : '原始模板' },
    { id: 'diff', label: '本次修改' },
  ];
  if (current) options.push({ id: 'local', label: '已部署的修改' });
  if (upgrade) options.push({ id: 'upstream', label: '上游变更' });
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <SegmentedControl
          ariaLabel="Compose 对比"
          value={view}
          options={options}
          onChange={(v) => {
            setConfirm(false);
            setView(v);
          }}
        />
        {value !== release.compose && (
          <Button size="sm" variant="ghost" onClick={() => setConfirm(true)}>
            使用{upgrade ? '目标' : '原始'}模板
          </Button>
        )}
      </div>
      {confirm && (
        <div className="flex flex-wrap items-center gap-2">
          <p className={muted}>覆盖当前编辑稿？已部署的历史版本会保留。</p>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              change(release.compose);
              setView('edit');
              setConfirm(false);
            }}
          >
            确认替换
          </Button>
          <Button variant="ghost" size="sm" onClick={() => setConfirm(false)}>
            取消
          </Button>
        </div>
      )}
      <div hidden={view !== 'edit'}>
        <TemplateCode
          label="编辑 Compose"
          value={value}
          change={change}
          issue={issue}
          disabled={disabled}
        />
      </div>
      {view === 'original' && <TemplateCode label="原始 Compose" value={release.compose} />}
      {view === 'diff' && (
        <Difference
          title="当前配置与编辑稿"
          before={current?.compose ?? release.compose}
          after={value}
        />
      )}
      {view === 'local' && current && (
        <Difference
          title="原始模板与当前部署"
          before={current.release.compose}
          after={current.compose}
        />
      )}
      {view === 'upstream' && current && (
        <Difference
          title={`模板 ${current.release.version} → ${release.version}`}
          before={current.release.compose}
          after={release.compose}
        />
      )}
      <p className={muted}>
        保留参数占位符，预览时会代入表单值并隐藏密码。请勿在文件中填写明文密钥。
      </p>
    </div>
  );
}

export function mergeTemplate(original: string, local: string, next: string) {
  if (original === local || local === next) return next;
  if (original === next) return local;
  // Only combine disjoint line edits. Ambiguous edits stay in the user's draft for manual review.
  const a = original.split('\n'),
    b = local.split('\n'),
    c = next.split('\n');
  if (a.length !== b.length || a.length !== c.length) return mergeImages(original, local, next);
  const key = (line: string) => line.match(/^(\s*[\w.-]+:)/)?.[1];
  if (
    a.some((line, n) => {
      const mine = b[n] ?? '',
        upstream = c[n] ?? '';
      if (line === mine && line === upstream) return false;
      if (!key(line) || key(line) !== key(mine) || key(line) !== key(upstream)) return true;
      return line !== mine && line !== upstream && mine !== upstream;
    })
  )
    return null;
  return a.map((line, n) => (line === b[n] ? c[n] : b[n])).join('\n');
}
