import { describe, expect, it } from 'vitest';

import {
  buildProjectModulePath,
  createDefaultEnabledModules,
  createMinimalEnabledModules,
  normalizeProjectTab,
  resolveProjectModuleFromSegment,
} from './project-space-types';

describe('project-space-types', () => {
  it('builds and resolves clean nested project sub-route paths', () => {
    expect(buildProjectModulePath('prj_01', 'overview')).toBe('/projects/prj_01');
    expect(buildProjectModulePath('prj_01', 'work_items')).toBe('/projects/prj_01/work-items');
    expect(buildProjectModulePath('prj_01', 'settings')).toBe('/projects/prj_01/settings');
    expect(resolveProjectModuleFromSegment('')).toBe('overview');
    expect(resolveProjectModuleFromSegment('work-items')).toBe('work_items');
    expect(resolveProjectModuleFromSegment('memory')).toBe('memory');
    expect(resolveProjectModuleFromSegment('unknown')).toBe('overview');
  });

  it('normalizes legacy tab aliases and unknown values safely', () => {
    expect(normalizeProjectTab(undefined)).toBe('overview');
    expect(normalizeProjectTab('handover')).toBe('memory');
    expect(normalizeProjectTab('tasks')).toBe('work_items');
    expect(normalizeProjectTab('sources')).toBe('sources');
    expect(normalizeProjectTab('settings')).toBe('settings');
    expect(normalizeProjectTab('nonexistent')).toBe('overview');
  });

  it('keeps required core modules enabled in both standard and minimal presets', () => {
    const standard = createDefaultEnabledModules();
    const minimal = createMinimalEnabledModules();

    for (const preset of [standard, minimal]) {
      expect(preset.overview).toBe(true);
      expect(preset.work_items).toBe(true);
      expect(preset.memory).toBe(true);
      expect(preset.settings).toBe(true);
    }
    expect(standard.docs).toBe(true);
    expect(minimal.docs).toBe(false);
    expect(minimal.iterations).toBe(false);
  });
});
