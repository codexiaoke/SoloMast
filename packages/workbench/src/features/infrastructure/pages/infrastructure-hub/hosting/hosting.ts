import {
  changeHosting,
  type HostingChangeWritable,
  type HostingRecord,
  type HostingSpec,
  isApiClientError,
  listHosting,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useApiClient } from '../../../../../core/api-context';
import { useWorkspace } from '../../../../../core/workspace-context';
import { message } from '../apps/store';

export type Change = HostingChangeWritable;
export type Item = HostingRecord;
export type Spec = HostingSpec;
export type Patch = (next: Partial<Spec>) => void;
export const kinds: Record<string, string> = {
  site: '网站',
  gateway: '网关',
  runtime: '运行环境',
  domain: '域名',
  certificate: '证书',
  template: '网站模板',
};
export const states: Record<string, string> = {
  draft: '草稿',
  busy: '执行中',
  unknown: '待核实',
  missing: '未部署',
  stopped: '已停用',
  running: '已生效',
  renewed: '证书已续签',
  saved: '已保存',
  failed: '执行失败',
  invalid: '配置无效',
  conflict: '配置冲突',
  unavailable: '服务不可用',
  removed: '已移除',
};
export const engines: Record<string, string> = {
  openresty: 'OpenResty',
  caddy: 'Caddy',
  nginx: '已有 Nginx',
};
export const siteTypes: Record<string, string> = {
  static: '静态网站',
  proxy: '反向代理',
  app: '应用商店',
  project: '项目服务',
  runtime: '运行环境',
  child: '子网站',
  redirect: '重定向',
  tcp: 'TCP 代理',
  udp: 'UDP 代理',
};
export const languages: Record<string, string> = {
  php: 'PHP',
  java: 'Java',
  node: 'Node.js',
  go: 'Go',
  python: 'Python',
  dotnet: '.NET',
};
export const toOptions = (map: Record<string, string>) =>
  Object.entries(map).map(([id, label]) => ({ id, label }));
export const resourceOptions = (list: Item[]) =>
  list.map((r) => ({ id: r.id, label: r.spec.name }));
export function problem(error: unknown) {
  const codes: Record<string, string> = {
    HOSTING_INVALID: '请检查名称、地址、目录和端口。代理目标需要协议、主机和端口。',
    HOSTING_CHANGED: '名称、域名或端口已占用，或另有修改。请刷新后重试。',
    HOSTING_LINK: '请检查关联资源。发布前先启用依赖，停用或移除前先解除网站引用。',
    HOSTING_ACME:
      '签发失败。HTTP 验证请检查域名解析和 80 端口，DNS 验证请检查 TXT 记录或服务连接。',
    VAULT_LOCKED: '请先在密钥管理中解锁保险库。',
    HOSTING_CAPABILITY: '请检查网关能力、证书有效期和域名覆盖范围。',
    HOSTING_DNS: '请核对区域、服务连接和写入权限。若请求超时，请先检查服务商处的记录。',
    HOSTING_DNS_CONFLICT: '已有同名冲突记录，未执行修改。请先在服务商处核对。',
    HOSTING_PORT: '监听端口已被服务器或其他配置占用，请更换端口或检查现有服务。',
    HOSTING_HOST: '请检查服务器是否在线，且已开启完全托管和应用管理。',
    HOSTING_GATEWAY: '请先在「网关设置」中为这台服务器配置网关。',
    HOSTING_CERT: '证书与私钥不匹配、已过期或未覆盖所有域名。',
    DEVICE_TIMEOUT: '设备未返回执行结果，请稍后检查状态。',
  };
  return (isApiClientError(error) && codes[error.code]) || message(error);
}
function useHostingClient() {
  const client = useApiClient();
  const { workspace } = useWorkspace();
  return {
    client,
    path: { workspaceId: workspace.id },
    queryKey: [workspace.id, 'hosting'] as const,
  };
}
export function useHosting() {
  const { client, path, queryKey } = useHostingClient();
  return useQuery({
    queryKey,
    queryFn: ({ signal }) => listHosting({ client, path, signal }),
    retry: false,
    gcTime: 0,
    refetchInterval: (q) => (q.state.data?.records.some((r) => r.state === 'busy') ? 4000 : 30000),
  });
}
export function useRead(
  item: Item,
  action: 'preview' | 'detail' | 'history' | 'logs' | 'dns',
  enabled = true,
) {
  const { client, path, queryKey } = useHostingClient();
  return useQuery({
    queryKey: [...queryKey, item.id, item.revision, action],
    enabled,
    retry: false,
    gcTime: 0,
    refetchOnWindowFocus: false,
    queryFn: ({ signal }) =>
      changeHosting({
        client,
        path,
        body: {
          action,
          id: item.id,
          revision: item.revision,
          version: action === 'detail' ? item.revision : undefined,
        },
        signal,
      }),
  });
}
export function useChange() {
  const { client, path, queryKey } = useHostingClient();
  const qc = useQueryClient();
  return useMutation({
    gcTime: 0,
    retry: false,
    networkMode: 'always',
    mutationFn: (body: Change) => changeHosting({ client, path, body }),
    onSettled: () => qc.invalidateQueries({ queryKey }),
  });
}
