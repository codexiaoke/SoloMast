import { createGitRepository, setGitVisibility } from '@solomast/api-client';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { z } from 'zod';
import { useApiClient } from '../../../../core/api-context';
import { Button } from '../../../../shared/components/ui/button';
import { Modal } from '../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { errorText } from '../../components/common';

const ignores = ['go', 'node', 'python', 'rust', 'java', 'generic'] as const;
const licenses = ['mit', 'apache-2.0', 'bsd-3-clause', 'gpl-3.0'] as const;
const form = z.object({
  name: z
    .string()
    .trim()
    .refine(
      (v) =>
        /^[a-z0-9][a-z0-9._-]{0,62}$/.test(v) &&
        !v.includes('..') &&
        !v.endsWith('.') &&
        !v.endsWith('.git'),
      '请用小写字母或数字开头，可包含点、短横线和下划线，最多 63 位。',
    ),
  description: z.string().max(1000, '描述最多 1000 字'),
  defaultBranch: z
    .string()
    .trim()
    .refine(
      (v) =>
        /^[A-Za-z0-9_][A-Za-z0-9_./-]{0,126}$/.test(v) &&
        !v.includes('..') &&
        !v.endsWith('.') &&
        v !== 'HEAD' &&
        v.split('/').every((p) => p && !p.startsWith('.') && !p.endsWith('.lock')),
      '请输入有效的分支名',
    ),
  gitignoreTemplate: z.enum(ignores).optional(),
  licenseTemplate: z.enum(licenses).optional(),
  initReadme: z.boolean(),
});
function templates<T extends string>(values: readonly T[]) {
  return [
    { id: '' as const, label: '不添加' },
    ...values.map((id) => ({ id, label: id === 'generic' ? '通用' : id.toUpperCase() })),
  ];
}
export function CreateRepoDialog({
  workspaceId,
  onClose,
}: {
  workspaceId: string;
  onClose: () => void;
}) {
  const client = useApiClient();
  const cache = useQueryClient();
  const navigate = useNavigate();
  const toast = useToastStore((s) => s.show);
  const [visible, setVisible] = useState<'private' | 'public'>('private');
  const [readme, setReadme] = useState('yes');
  const [ignore, setIgnore] = useState<'' | (typeof ignores)[number]>('');
  const [license, setLicense] = useState<'' | (typeof licenses)[number]>('');
  const [errors, setErrors] = useState<Record<string, string[]>>({});
  const create = useMutation({
    mutationKey: [workspaceId, 'repos', 'create'],
    mutationFn: async (body: z.infer<typeof form>) => {
      const repo = await createGitRepository({ client, path: { workspaceId }, body });
      if (visible === 'public') {
        try {
          await setGitVisibility({
            client,
            path: { workspaceId, repositoryId: repo.id },
            body: { visibility: 'public', confirmPublicHistory: true },
          });
        } catch {
          toast('仓库已创建，公开操作未确认，请核对可见性。');
        }
      }
      return repo;
    },
    onSuccess: (repo) => {
      void cache.invalidateQueries({ queryKey: [workspaceId, 'repos', 'list'] });
      void navigate({ to: `/repos/${repo.id}` });
    },
  });
  return (
    <Modal
      open
      title="新建仓库"
      onClose={() => {
        if (!create.isPending) onClose();
      }}
    >
      <form
        noValidate
        className="repo-stack text-[13px]"
        onSubmit={(e) => {
          e.preventDefault();
          if (create.isPending) return;
          const parsed = form.safeParse({
            ...Object.fromEntries(new FormData(e.currentTarget)),
            initReadme: readme === 'yes',
            gitignoreTemplate: ignore || undefined,
            licenseTemplate: license || undefined,
          });
          setErrors(parsed.success ? {} : parsed.error.flatten().fieldErrors);
          if (parsed.success) create.mutate(parsed.data);
        }}
      >
        {(
          [
            ['name', '仓库名称'],
            ['description', '描述（可选）'],
            ['defaultBranch', '默认分支'],
          ] as const
        ).map(([name, label]) => (
          <label className="grid gap-1" key={name}>
            {label}
            <input
              className="repo-field"
              name={name}
              aria-invalid={!!errors[name]}
              defaultValue={name === 'defaultBranch' ? 'main' : ''}
            />
            {errors[name] && <span className="repo-error">{errors[name][0]}</span>}
          </label>
        ))}
        <div className="grid grid-cols-2 gap-3">
          <div>
            可见性
            <PopoverSelect
              ariaLabel="可见性"
              fullWidth
              value={visible}
              onChange={setVisible}
              options={[
                { id: 'private', label: '私有' },
                { id: 'public', label: '公开' },
              ]}
            />
          </div>
          <div>
            README
            <PopoverSelect
              ariaLabel="初始化说明"
              fullWidth
              value={readme}
              onChange={setReadme}
              options={[
                { id: 'yes', label: '生成 README' },
                { id: 'no', label: '不添加' },
              ]}
            />
          </div>
          <div>
            .gitignore 模板
            <PopoverSelect
              ariaLabel="忽略文件模板"
              fullWidth
              value={ignore}
              options={templates(ignores)}
              onChange={setIgnore}
            />
          </div>
          <div>
            许可证模板
            <PopoverSelect
              ariaLabel="许可证模板"
              fullWidth
              value={license}
              options={templates(licenses)}
              onChange={setLicense}
            />
          </div>
        </div>
        {visible === 'public' && (
          <p className="text-[var(--sm-tint-amber-fg)]">
            所有人都能匿名克隆、下载代码，查看完整提交历史、作者信息和公开讨论。请勿提交密钥。
          </p>
        )}
        {create.error && (
          <p className="repo-error" role="alert">
            {errorText(create.error)}
          </p>
        )}
        <div className="repo-bar justify-end">
          <Button disabled={create.isPending} variant="ghost" onClick={onClose}>
            取消
          </Button>
          <Button type="submit" disabled={create.isPending}>
            {create.isPending ? '创建中…' : visible === 'public' ? '确认创建并公开' : '创建仓库'}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
