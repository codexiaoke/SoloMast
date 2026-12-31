import type { VaultInventory, VaultItem } from '@solomast/api-client';

export const scopes: Record<string, string> = {
  personal: '个人保险库',
  workspace: '工作空间',
  project: '项目',
  environment: '指定环境',
};
export const providers: Record<string, string> = {
  tencent: '腾讯云',
  cloudflare: 'Cloudflare',
  github: 'GitHub',
};
export const kinds: Record<string, string> = {
  login: '登录账号',
  api: 'API 密钥',
  access: '云访问密钥',
  token: '访问令牌',
  database: '数据库凭证',
  ssh: 'SSH 密钥',
  certificate: '证书',
  generic: '通用密钥',
  note: '安全笔记',
};
export const fieldLabels: Record<string, string> = {
  username: '用户名',
  password: '密码',
  url: '登录网址',
  host: '主机与端口',
  database: '数据库名',
  accessId: 'Access Key ID',
  secret: 'Access Key Secret',
  token: '令牌',
  privateKey: '私钥',
  passphrase: '私钥口令',
  certificate: '证书内容',
  value: '密钥内容',
  note: '备注',
};
export const formats: Record<string, string[]> = {
  login: ['username', 'password', 'url'],
  api: ['token'],
  access: ['accessId', 'secret'],
  token: ['token'],
  database: ['username', 'password', 'host', 'database'],
  ssh: ['privateKey', 'passphrase'],
  certificate: ['certificate', 'privateKey'],
  generic: ['value'],
  note: [],
};
export const sensitive = ['password', 'token', 'secret', 'privateKey', 'passphrase', 'value'];
export function targetName(
  data: Pick<VaultInventory, 'targets'>,
  projectId: string,
  environment: string,
) {
  return [
    data.targets.find((p) => p.id === projectId)?.name ?? (projectId ? '项目不可用' : ''),
    environment,
  ]
    .filter(Boolean)
    .join(' / ');
}
export function scopeName(item: VaultItem, data: VaultInventory) {
  return targetName(data, item.projectId, item.environment) || scopes[item.scope];
}
export function randomPassword() {
  const letters = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%*-_';
  const out: string[] = [];
  while (out.length < 24) {
    const [n] = crypto.getRandomValues(new Uint8Array(1));
    if (n !== undefined && n < 256 - (256 % letters.length))
      out.push(letters[n % letters.length] ?? '');
  }
  return out.join('');
}
export function expiration(item: Pick<VaultItem, 'expires'>) {
  if (!item.expires) return '';
  const remaining = Date.parse(`${item.expires}T23:59:59.999Z`) - Date.now();
  return remaining < 0 ? '已过期' : remaining < 7 * 86400000 ? '即将到期' : '';
}
export const events: Record<string, string> = {
  create: '创建条目',
  edit: '编辑信息',
  rotate: '更换内容',
  reveal: '查看内容',
  grant: '更新授权',
  favorite: '更新收藏',
  use: '使用凭证',
  save: '保存连接',
  check: '检测连接',
  disable: '停用',
  enable: '启用',
  restore: '恢复条目',
  trash: '移入回收站',
};
