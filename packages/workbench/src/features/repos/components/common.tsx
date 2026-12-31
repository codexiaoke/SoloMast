import { isApiClientError } from '@solomast/api-client';
import { lazy, type ReactNode, Suspense, useState } from 'react';
import { Button } from '../../../shared/components/ui/button';

const MarkdownBody = lazy(() => import('./markdown'));
export function MarkdownView({ content, path }: { content: string; path: string }) {
  return (
    <Suspense fallback={<Pending error={null} />}>
      <MarkdownBody content={content} path={path} />
    </Suspense>
  );
}

export function relative(value: string) {
  const seconds = Math.max(0, (Date.now() - Date.parse(value)) / 1000);
  if (seconds < 60) return '刚刚';
  if (seconds < 3600) return `${Math.floor(seconds / 60)} 分钟前`;
  if (seconds < 86400) return `${Math.floor(seconds / 3600)} 小时前`;
  if (seconds < 86400 * 30) return `${Math.floor(seconds / 86400)} 天前`;
  return new Date(value).toLocaleDateString('zh-CN');
}
export function bytes(n: number) {
  const unit = n < 1024 ? 0 : Math.min(4, Math.floor(Math.log2(n) / 10));
  return `${(n / 1024 ** unit).toFixed(unit ? 1 : 0)} ${['B', 'KiB', 'MiB', 'GiB', 'TiB'][unit]}`;
}
export function isEmpty(error: unknown) {
  return isApiClientError(error) && error.code === 'EMPTY_REPOSITORY';
}
export function errorText(error: unknown) {
  if (!isApiClientError(error)) return '请求失败，请稍后重试';
  if (isEmpty(error)) return '空仓库 · 待首次推送';
  switch (error.code) {
    case 'REF_CHANGED':
      return '分支已更新，本次未提交。请先复制草稿，再刷新并核对变更。';
    case 'PULL_REQUEST_REQUIRED':
      return '此分支受保护，请通过合并请求提交。';
    case 'FILE_TOO_LARGE':
      return '文件超过读取上限，请下载源码包查看。';
    case 'PATH_NOT_FOUND':
      return '此版本没有该路径';
    case 'REF_NOT_FOUND':
      return '找不到该分支、标签或提交';
    case 'MERGE_CONFLICT':
      return '存在合并冲突，请在本地解决。';
    case 'REPOSITORY_EXISTS':
      return '仓库名称已被占用';
    case 'PULL_MIRROR_READ_ONLY':
      return '拉取镜像为只读状态';
  }
  if (error.status === 403) return '当前账号没有操作权限';
  if (error.status === 404) return '仓库不存在或无法访问';
  if (error.status === 503) return '托管服务暂不可用';
  if (error.status === 409) return '操作存在冲突，请刷新后重试';
  if (error.status === 400) return '请检查名称、路径或版本是否有效';
  return '请求失败，请稍后重试';
}
export function Pending({ error, children }: { error: unknown; children?: ReactNode }) {
  return (
    <div role="status" className="repo-well repo-sub">
      {error ? errorText(error) : '正在加载…'}
      {children}
    </div>
  );
}
export function Copy({ text, label = '复制' }: { text: string; label?: string }) {
  const [state, set] = useState('');
  return (
    <Button
      size="sm"
      variant="secondary"
      title={label}
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(text);
          set('已复制');
        } catch {
          set('复制失败');
        }
        setTimeout(() => set(''), 1800);
      }}
    >
      {state || label}
    </Button>
  );
}
export function download(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = name.replace(/[/\\]/g, '-');
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 30000);
}
