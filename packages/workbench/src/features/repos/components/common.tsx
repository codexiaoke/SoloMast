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
    case 'WEBHOOK_CONFIG_CHANGED':
      return '订阅配置已变更，旧投递不能重试。请用当前配置测试 Ping。';
    case 'MIRROR_APPROVAL_CHANGED':
      return '同步报告已变化，请重新核对阻断引用。';
    case 'RESTORE_PREVIEW_STALE':
      return '仓库已变化，请重新预演恢复。';
    case 'RESTORE_ATTACHMENT_CONFLICT':
      return '附件存在冲突，无法恢复。';
    case 'RELEASE_TAG_DRIFTED':
    case 'RELEASE_TAG_MISSING':
      return '标签已变动，请核对提交并重新保存草稿。';
    case 'SECRET_PURPOSE_FORBIDDEN':
      return '密钥不可用，请检查密钥类型和使用权限。';
    case 'REF_CHANGED':
      return '分支已更新，本次未提交。请先复制草稿，再刷新并核对变更。';
    case 'REPOSITORY_CHANGED':
    case 'POLICY_CHANGED':
      return '仓库资料或保护规则已被更新，请刷新并核对后再保存。';
    case 'DELETE_DENIED':
      return '分支保护规则禁止删除此分支。';
    case 'PROTECTED_DEFAULT_BRANCH':
      return '不能删除默认分支。';
    case 'REF_EXISTS':
      return '分支或标签已存在，请更换名称。';
    case 'FORK_DIVERGED':
      return '分支已分叉，请在本地合并后重试。';
    case 'PR_MERGE_BLOCKED':
      return '合并条件已变化，请重新检查冲突和保护规则。';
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
    case 'PULL_REQUEST_NOT_FOUND':
      return '合并请求不存在或未公开';
    case 'INVALID_PR_STATE':
      return '当前状态不支持此操作。请刷新合并请求。';
    case 'SSH_KEY_ALREADY_REGISTERED':
      return '此 SSH 公钥已登记，请使用其他公钥。';
    case 'REVERT_MULTI_COMMIT_UNSUPPORTED':
      return '变基合并包含多个提交，请按相反顺序逐个撤销。';
    case 'PRIVATE_UPSTREAM_FORK':
      return '私有上游的派生仓库必须保持私有。';
    case 'REPOSITORY_NAME_TAKEN':
    case 'REPOSITORY_EXISTS':
      return '仓库名称已被占用';
    case 'REPOSITORY_PULL_MIRROR_READONLY':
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
  a.download =
    name.replace(/[/\\:*?"<>|\p{Cc}\p{Cf}]/gu, '-').replace(/^\.+|[. ]+$/g, '') || 'download';
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 30000);
}
