import { describe, expect, it, vi } from 'vitest';
import { getDomainSidebarItems } from '../shared/components/layout/sidebar-config';
import { buildCommandItems, resolveRouteContext } from './console-navigation';

describe('external Agent credentials', () => {
  it('links the settings sidebar and command palette to the same workspace page', () => {
    const route = '/settings?tab=agent-credentials';
    const settings = getDomainSidebarItems('settings', 0, 0);
    const entry = settings.find((item) => item.to === route);
    expect(entry?.label).toBe('Agent 凭证');
    expect(getDomainSidebarItems('ai', 0, 0).some((item) => item.to === route)).toBe(false);
    const onNavigateTarget = vi.fn();
    const commands = buildCommandItems({
      projects: [],
      tasks: [],
      approvals: [],
      onNavigateTarget,
      onToggleTheme: vi.fn(),
    });
    commands.find((item) => item.title === entry?.label)?.onSelect();
    expect(onNavigateTarget).toHaveBeenCalledWith(route);
    expect(
      resolveRouteContext('/settings', '?tab=agent-credentials&projectId=p', []),
    ).toMatchObject({
      domain: 'settings',
      activeKey: entry?.key,
      title: entry?.label,
    });
  });

  it('keeps vault secrets and platform AI separate', () => {
    expect(resolveRouteContext('/settings', '', []).activeKey).toBe('settings-secrets');
    expect(resolveRouteContext('/agents', '', []).activeKey).toBe('ai-models');
    expect(resolveRouteContext('/agents', '?tab=sessions', []).activeKey).toBe('ai-sessions');
  });
});
