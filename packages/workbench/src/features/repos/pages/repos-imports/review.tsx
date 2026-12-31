import {
  type GitImportInput,
  type GitImportPreviewResult,
  type GitImportSource,
  startGitImports,
} from '@solomast/api-client';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useApiClient } from '../../../../core/api-context';
import { Button } from '../../../../shared/components/ui/button';
import { repoFields } from '../../api/validation';
import { useRepositories } from '../../api/workspace';
import { Failure, Field, Toggle } from '../../components/action';

interface Props {
  workspaceId: string;
  first: () => void;
}
interface Row extends GitImportPreviewResult {
  source: GitImportSource;
  name: string;
  selected: boolean;
  accepted?: boolean;
  line: number;
}
export function Review({
  workspaceId,
  initial,
  back,
  first,
}: Props & { initial: Row[]; back: () => void }) {
  const client = useApiClient();
  const cache = useQueryClient();
  const existing = useRepositories(workspaceId);
  const [rows, setRows] = useState(initial);
  const chosen = rows.filter((r) => r.selected && r.preview && !r.accepted);
  const issue = (row: Row) => {
    const parsed = repoFields.name.safeParse(row.name);
    if (!parsed.success) return parsed.error.issues[0]?.message;
    if (
      existing.data?.some((r) => r.name === parsed.data) ||
      chosen.some((r) => r !== row && r.name.trim() === parsed.data)
    )
      return '仓库名称重复，请修改';
  };
  const start = useMutation({
    mutationKey: [workspaceId, 'repos', 'imports', 'start'],
    gcTime: 0,
    mutationFn: () => {
      const items: GitImportInput[] = chosen.map((r) => ({
        ...r.source,
        targetName: r.name.trim(),
        previewId: r.preview?.previewId,
      }));
      return startGitImports({ client, path: { workspaceId }, body: { items } });
    },
    onSuccess: ({ items }) => {
      setRows(
        rows.map((r) => {
          const result = items[chosen.indexOf(r)];
          if (!result) return r;
          return {
            ...r,
            accepted: !!result.importId,
            selected: !result.importId,
            errorCode: result.errorCode,
            errorMessage: result.errorMessage,
          };
        }),
      );
      first();
      // A batch may reserve names even if some sources fail.
      for (const key of ['imports', 'list'])
        void cache.invalidateQueries({ queryKey: [workspaceId, 'repos', key] });
    },
  });
  function change(row: Row, patch: Partial<Row>) {
    setRows(rows.map((r) => (r === row ? { ...r, ...patch } : r)));
  }
  return (
    <fieldset className="repo-card repo-stack" disabled={start.isPending}>
      <h2>2 · 核对迁入内容</h2>
      <p className="repo-sub">新仓库默认为私有。迁入时检查 LFS 缺件和子模块，结果见任务详情。</p>
      {rows.map((row) => (
        <div key={row.line} className="repo-row space-y-2">
          <p className="sm-mono">
            {row.line} · {row.preview?.sourceUrl ?? row.source.sourceUrl}
          </p>
          {row.accepted ? (
            <p className="text-[var(--sm-tint-emerald-fg)]">已提交 · {row.name}</p>
          ) : (
            row.preview && (
              <>
                <Toggle checked={row.selected} set={(selected) => change(row, { selected })}>
                  迁入 · {row.preview.defaultBranch || '未指定默认分支'} ·{' '}
                  {row.preview.branches.length} 分支 · {row.preview.tags.length} 标签
                </Toggle>
                <Field
                  label={`目标仓库名 ${row.line}`}
                  value={row.name}
                  set={(name) =>
                    change(row, { name, errorCode: undefined, errorMessage: undefined })
                  }
                  error={issue(row)}
                />
              </>
            )
          )}
          {(row.errorCode || row.errorMessage) && (
            <p className="repo-error">
              {row.errorCode === 'GIT_PROBE_FAILED'
                ? '无法访问远端，请检查认证、地址及出站访问策略。'
                : row.errorMessage}{' '}
              {row.errorCode}
            </p>
          )}
        </div>
      ))}
      <div className="repo-bar">
        <Button variant="secondary" onClick={back}>
          返回输入
        </Button>
        <Button disabled={!chosen.length || chosen.some(issue)} onClick={() => start.mutate()}>
          {start.isPending ? '提交中…' : '开始迁入'}
        </Button>
      </div>
      <Failure error={start.error} />
    </fieldset>
  );
}
