import { useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { field, muted } from '../apps/store';
import { TemplateCode } from '../apps/template-code';
import { type EditProps, Field, Input, Pick, Toggle, warn } from './fields';
import { type Item, problem, resourceOptions, type Spec, useRead } from './hosting';
import { fillTemplate } from './website-model';

export function Content({ v, patch, items }: EditProps) {
  const website = v.kind === 'site';
  const templates = items.filter((r) => r.spec.kind === 'template');
  const [mode, setMode] = useState(v.directory ? 'dir' : v.format === 'zip' ? 'zip' : 'html');
  const [error, setError] = useState('');
  const [item, setItem] = useState<Item>();
  async function read(file: File) {
    setError('');
    try {
      if (file.size > (mode === 'zip' ? 576 : 768) * 1024) throw Error();
      if (mode === 'zip') {
        const bytes = new Uint8Array(await file.arrayBuffer());
        let binary = '';
        for (let j = 0; j < bytes.length; j += 8192)
          binary += String.fromCharCode(...bytes.subarray(j, j + 8192));
        patch({ content: btoa(binary), format: 'zip' });
      } else patch({ content: await file.text(), format: 'html' });
    } catch {
      setError('文件读取失败或超过大小限制。');
    }
  }
  return (
    <div className="space-y-3 sm:col-span-2">
      <SegmentedControl
        ariaLabel="内容来源"
        options={[
          { id: 'html', label: 'HTML' },
          { id: 'zip', label: 'ZIP 压缩包' },
          ...(website
            ? [
                { id: 'dir', label: '服务器目录' },
                { id: 'template', label: '从模板创建' },
              ]
            : []),
        ]}
        value={mode}
        onChange={(next) => {
          setMode(next);
          setItem(undefined);
          setError('');
          patch({
            directory: '',
            content: '',
            format: next === 'zip' ? 'zip' : 'html',
            templateId: '',
          });
        }}
      />
      {mode === 'dir' ? (
        <Input
          label="网站目录"
          required
          value={v.directory}
          set={(directory) => patch({ directory })}
          placeholder="/var/www/blog"
          hint="发布时复制 /var/www/ 或 /srv/solomast/ 下的公开目录。限 256 MiB，隐藏文件不会复制。"
        />
      ) : mode === 'template' ? (
        <>
          <Pick
            label="网站模板"
            value={item?.id}
            set={(id) => setItem(templates.find((r) => r.id === id))}
            options={resourceOptions(templates)}
            hint={!templates.length ? '请先在「网站模板」创建模板。' : ''}
          />
          {item && (
            <Fill
              key={item.id}
              item={item}
              done={(data) => {
                patch(data);
                setMode(data.format === 'zip' ? 'zip' : 'html');
              }}
            />
          )}
        </>
      ) : (
        <>
          <Field
            label={mode === 'zip' ? '上传 ZIP' : '导入 HTML 文件'}
            hint={
              mode === 'zip'
                ? v.content
                  ? '已载入 ZIP。重新选择将替换原文件。'
                  : '文件不超过 576 KiB，解压后不超过 12 MiB，首页放在根目录。'
                : '也可在编辑器内直接编写，最多 768 KiB。'
            }
          >
            <input
              type="file"
              className={`${field} file:mr-2 file:cursor-pointer file:text-[var(--sm-tint-indigo-fg)]`}
              aria-label="选择文件"
              accept={mode === 'zip' ? '.zip' : '.html,.htm'}
              onChange={(e) => {
                const f = e.target.files?.[0];
                if (f) void read(f);
              }}
            />
          </Field>
          {mode === 'html' && (
            <TemplateCode
              value={v.content ?? ''}
              label="网页内容"
              filename="index.html"
              placeholder="输入 HTML 或导入文件"
              change={(content) => patch({ content })}
            />
          )}
          {error && (
            <p role="alert" className={warn}>
              {error}
            </p>
          )}
        </>
      )}
      {website && (
        <>
          <Input
            label="默认文档"
            value={v.index}
            placeholder="index.html"
            set={(index) => patch({ index })}
          />
          <Toggle label="单页应用回退到首页" value={v.spa} set={(spa) => patch({ spa })} />
        </>
      )}
    </div>
  );
}
function Fill({ item, done }: { item: Item; done: (data: Partial<Spec>) => void }) {
  const query = useRead(item, 'detail');
  const t = query.data?.history[0]?.spec;
  const [values, set] = useState<Record<string, string>>({});
  if (!t) return <p className={muted}>{query.error ? problem(query.error) : '正在读取模板…'}</p>;
  const body = t.content ?? '';
  const vars =
    t.format === 'zip'
      ? []
      : [...new Set(Array.from(body.matchAll(/\{\{([^{}\n]+)\}\}/g), (m) => m[1]?.trim() ?? ''))];
  return (
    <>
      {vars.map((k) => (
        <Input
          key={k}
          label={k}
          value={Object.hasOwn(values, k) ? values[k] : ''}
          set={(val) => set({ ...values, [k]: val })}
        />
      ))}
      <Button
        variant="secondary"
        disabled={vars.some((k) => !Object.hasOwn(values, k) || !values[k])}
        onClick={() =>
          done({
            content: t.format === 'zip' ? body : fillTemplate(body, values),
            format: t.format,
            templateId: item.id,
          })
        }
      >
        载入模板
      </Button>
    </>
  );
}
