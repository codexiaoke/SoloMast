import {
  type AppChange,
  type AppDevice,
  type AppInstance,
  type AppRelease,
  type AppSource,
  changeAppStore,
  isApiClientError,
  listAppStore,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useApiClient } from '../../../../../core/api-context';
import { useWorkspace } from '../../../../../core/workspace-context';

export const field =
  'w-full min-w-0 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[13px] text-[var(--sm-text)]';
export const muted = 'text-xs leading-5 text-[var(--sm-text-muted)]';
export const stateName: Record<string, string> = {
  running: '运行中',
  stopped: '已停止',
  busy: '操作中',
  failed: '执行失败',
  backup_failed: '备份失败',
  unknown: '状态未知',
  missing: '未找到容器',
  degraded: '服务异常',
  removed: '已卸载',
};
export const kindName: Record<string, string> = {
  official: '官方',
  private: '私有',
  public: '第三方',
  local: '本地',
};
export interface Draft {
  deviceId?: string;
  source?: AppSource;
  release: AppRelease;
  instance?: AppInstance;
  compose?: string;
  params?: Record<string, string>;
}
export function hostIssue(d?: AppDevice) {
  if (!d) return '暂无设备，请先在「服务器与设备」接入主机。';
  if (!d.online) return '设备离线，请恢复连接或选择其他设备。';
  if (!d.allowed) return '请在设备安装向导中开启完全托管和应用管理，并确认远程管理未暂停。';
  if (!d.docker) return '此设备未检测到 Docker，请先安装 Docker 和 Compose 插件。';
  return '';
}
export function message(error: unknown) {
  if (!error) return '';
  const codes: Record<string, string> = {
    APP_TEMPLATE_INVALID:
      '请检查 Compose 语法、镜像标签、参数和端口。使用命名卷，密码请改用占位符。',
    APP_CHANGED: '名称已占用、版本已锁定或数据已变化，请重新打开检查。',
    APP_SOURCE_ADDRESS: '请使用可公开访问的 HTTPS 索引地址。',
    APP_SOURCE_FETCH: '索引读取失败，请检查原始文件地址和访问令牌。',
    APP_HOST: '设备离线、尚未授权或未安装 Docker。',
    APP_COMPOSE: '设备校验失败，请检查 Compose 插件和服务配置。',
    APP_MIGRATION: 'PostgreSQL 跨主版本需新建实例并迁移数据。',
    APP_RESOURCES: '目标设备可用内存或磁盘空间不足。',
    APP_PORT: '主机端口已被占用，请换一个端口。',
    DEVICE_OWNER_REQUIRED: '仅工作空间所有者和面板超级管理员可管理应用。',
    SECURE_DEVICE_CHANNEL_REQUIRED: '请通过 HTTPS 或本机地址访问应用商店。',
    DEVICE_BUSY: '设备正在处理其他操作，请稍后重试。',
    DEVICE_REFUSED: '设备拒绝了操作，请检查本机权限。',
  };
  return (isApiClientError(error) && codes[error.code]) || '请求失败，请检查连接和权限。';
}

function useStoreClient() {
  const client = useApiClient();
  const { workspace } = useWorkspace();
  return { client, path: { workspaceId: workspace.id }, queryKey: [workspace.id, 'apps'] as const };
}
export function useStoreIndex() {
  const { client, path, queryKey } = useStoreClient();
  return useQuery({
    queryKey,
    queryFn: async ({ signal }) => {
      const index = await listAppStore({ client, path, signal });
      // Older panels can still provide native Git management without a catalog.
      if (
        !Array.isArray(index?.instances) ||
        !Array.isArray(index?.sources) ||
        !Array.isArray(index?.devices)
      )
        throw new Error('App catalog unavailable');
      return index;
    },
    gcTime: 0,
    retry: false,
    refetchInterval: (q) =>
      q.state.data?.instances.some((i) => i.state === 'busy') ? 4000 : 30000,
  });
}
export function useStoreChange() {
  const { client, path, queryKey } = useStoreClient();
  const qc = useQueryClient();
  return useMutation({
    gcTime: 0,
    networkMode: 'always',
    retry: false,
    mutationFn: (body: AppChange) => changeAppStore({ client, path, body }),
    onSettled: (_result, _error, body) => {
      if (!['preview', 'reveal', 'history'].includes(body.action))
        return qc.invalidateQueries({ queryKey, exact: true });
    },
  });
}
export function versionsFor(sources: AppSource[], i: AppInstance) {
  const source = sources.find((s) => s.id === i.sourceId);
  const versions = source?.releases.filter((r) => r.app === i.app) ?? [];
  return {
    source,
    update:
      versions[0] && versions[0].version !== i.current.release.version ? versions[0] : undefined,
  };
}
export function size(mb: number) {
  return mb >= 1024 ? `${(mb / 1024).toFixed(1)} GB` : `${Math.floor(mb)} MB`;
}
export function suggested(name: string, data: AppInstance[]) {
  let n = 1;
  while (data.some((i) => i.name === `${name}-${n}`)) n++;
  return `${name}-${n}`;
}
