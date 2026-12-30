import type { ProjectMemory } from '@solomast/api-client';
import { describe, expect, it } from 'vitest';
import {
  filterMemories,
  fromAgent,
  memoryAuthor,
  memoryPreview,
  memoryTitle,
  readBrief,
} from './project-memory';

const original: ProjectMemory = {
  id: 'mem_one',
  projectId: 'prj_demo',
  workspaceId: 'wks_test',
  kind: 'handoff',
  title: 'Yesterday',
  content: 'Free form',
  sourceType: 'manual',
  sourceId: 'usr_a',
  createdBy: 'usr_a',
  confirmed: true,
  metadata: {},
  createdAt: '2026-11-20T00:00:00Z',
  updatedAt: '2026-11-20T00:00:00Z',
};

describe('project memory', () => {
  it('keeps legacy free text intact and never infers a clean branch', () => {
    const row = { ...original, content: 'A\n\nNext steps:\nB' };
    expect(readBrief(row)).toMatchObject({ summary: row.content, next: '', syncState: 'unknown' });
  });
  it('recovers old MCP branch and next steps without reclassifying manual notes', () => {
    const row = {
      ...original,
      title: '[CLI] Handover',
      content: 'Done\n\nBranch: fix/export (sync: ahead)\n\nNext steps:\nPush\nTest',
      metadata: { agentId: 'agt_cli', reportId: 'arep_first' },
    };
    expect(readBrief(row)).toMatchObject({
      summary: 'Done',
      branch: 'fix/export',
      syncState: 'ahead',
      next: 'Push\nTest',
    });
    expect(memoryAuthor(row)).toBe('CLI');
    expect(memoryAuthor({ ...row, sourceId: '' }, 'usr_a')).toBe('我');
  });
  it('attributes structured reports and retains the original goal', () => {
    const row = {
      ...original,
      sourceType: 'agent_report',
      sourceId: 'arep_1',
      title: 'Ship',
      confirmed: false,
      metadata: {
        agentName: 'CLI',
        summary: 'Built',
        next: 'Test',
        questions: 'Ask owner',
        artifacts: 'report.md',
        acceptance: 'Pass',
        syncState: 'dirty',
      },
    };
    expect(readBrief(row)).toMatchObject({
      summary: 'Built',
      questions: 'Ask owner',
      acceptance: 'Pass',
      artifacts: 'report.md',
    });
    expect(memoryAuthor(row)).toBe('CLI');
    expect(memoryTitle(row)).toBe('Ship');
    expect(memoryPreview(row)).toContain('Test');
    expect(memoryTitle({ ...row, title: '[CLI] Handover' })).toBe('Agent 交接');
  });
  it('shows the reporting agent separately from an independent confirmation', () => {
    const row: ProjectMemory = {
      ...original,
      kind: 'decision',
      sourceType: 'agent',
      sourceId: '',
      confirmed: false,
      metadata: { agentName: 'Build agent', outcome: 'rejected' },
    };
    expect(fromAgent(row)).toBe(true);
    expect(memoryAuthor(row, 'usr_a')).toBe('Build agent');
    expect(filterMemories([row], 'handoff', '已否决')).toEqual([row]);
    expect(memoryAuthor({ ...row, sourceType: 'manual' }, 'usr_a')).toBe('我');
    expect(
      memoryPreview({
        ...row,
        sourceType: 'manual',
        confirmed: true,
        content: '结论：已否决\n\nReason',
      }),
    ).toBe('Reason');
  });
  it('keeps research and origin together and searches other categories by content', () => {
    const report: ProjectMemory = {
      ...original,
      id: 'report',
      kind: 'research_report',
      title: 'Research Report: Market',
      confirmed: false,
      content: 'Evidence',
      metadata: { summary: 'Findings' },
    };
    const idea: ProjectMemory = {
      ...original,
      id: 'idea',
      kind: 'idea_origin',
      title: 'Originating Idea: Initial plan',
    };
    const rows = [report, original, idea];
    expect(filterMemories(rows, 'archive', '')).toEqual([report, idea]);
    expect(filterMemories(rows, 'handoff', ' evidence ')).toEqual([report]);
    expect(memoryPreview(report)).toBe('Findings');
    expect(memoryTitle(idea)).toBe('Initial plan');
  });
});
