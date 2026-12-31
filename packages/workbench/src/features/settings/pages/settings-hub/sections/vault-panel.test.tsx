import type { VaultInventory, VaultItem } from '@solomast/api-client';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import type { Vault } from '../use-vault';
import { VaultBrowser } from './vault-browser';
import { VaultPanel } from './vault-panel';

const vault = { userId: 'owner' } as Vault;
const data: VaultInventory = {
  entries: [],
  targets: [],
  members: [],
  session: { configured: true, unlocked: true },
};
const entry: VaultItem = {
  id: 'login',
  name: 'Example account',
  kind: 'login',
  scope: 'personal',
  ownerId: 'owner',
  revision: 1,
  folder: '',
  favorite: false,
  disabled: false,
  trashed: false,
  canView: true,
  canManage: true,
  canUse: false,
  revealable: true,
  provider: '',
  projectId: '',
  environment: '',
  expires: '',
  updated: '2026-12-31T00:00:00Z',
  usage: [],
  grants: [],
  history: [],
};
function render(entries: VaultItem[]) {
  return renderToStaticMarkup(
    <VaultPanel data={{ ...data, entries }} vault={vault} security={null} />,
  );
}

describe('vault layout', () => {
  it('replaces empty panes with type shortcuts and keeps machine keys reachable', () => {
    const html = render([]);
    expect(html).toContain('添加第一个条目');
    expect(html).toContain('模型与 Git 密钥');
    for (const kind of ['登录账号', 'API 密钥', 'SSH 密钥', '安全笔记'])
      expect(html).toContain(kind);
    expect(html).not.toContain('搜索保险库');
    expect(html).not.toContain('保险库筛选');
  });

  it('keeps the recycle bin accessible when it contains every entry', () => {
    const html = render([{ ...entry, trashed: true }]);
    expect(html).toContain('查看回收站');
    expect(html).not.toContain('添加第一个条目');
    expect(html).not.toContain('>分类<');
    expect(html).not.toContain(entry.name);
  });

  it('shows the selected entry only when it matches the current search', () => {
    expect(render([entry])).toContain('查看内容');
    const html = renderToStaticMarkup(
      <VaultBrowser
        data={{ ...data, entries: [entry] }}
        vault={vault}
        filter="all"
        search="missing"
        selected={entry.id}
        onFilter={() => {}}
        onSearch={() => {}}
        onSelect={() => {}}
      />,
    );
    expect(html).toContain('清空搜索');
    expect(html).not.toContain('查看内容');
    expect(html).not.toContain(entry.name);
  });
});
