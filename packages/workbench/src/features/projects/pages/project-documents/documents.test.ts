import type { DocumentHeader } from '@solomast/api-client';
import { describe, expect, it } from 'vitest';
import { directory, documentTarget, headings, linkedTasks } from './documents';

const source: DocumentHeader = {
  id: 'doc_a',
  version: 2,
  path: 'docs/index.md',
  repository: 'example.org/team/spec',
  commit: 'abcd',
  title: '目录',
  category: '技术设计',
  status: 'draft',
  summary: '新增章节',
  decision: '',
  agentId: 'agt_a',
  agentName: 'Agent',
  createdAt: '2026-12-30T00:00:00Z',
  workItemIds: ['wit_1'],
};

describe('project document reader', () => {
  it('keeps original heading line numbers and skips fenced code', () => {
    const body = [
      '# 标题',
      '~~~~md',
      '## 示例',
      '~~~',
      '## 示例',
      '~~~~',
      '',
      '  ## 条件 ###',
      '    # 注释',
    ];
    expect(headings(body.join('\r\n'))).toEqual([
      { level: 1, label: '标题', line: 1 },
      { level: 2, label: '条件', line: 8 },
    ]);
  });

  it('lists requirements first and moves archived files to the end without changing cache order', () => {
    const rows: DocumentHeader[] = [
      source,
      { ...source, id: 'doc_b', category: '产品需求', status: 'archived' },
      { ...source, id: 'doc_c', category: '产品需求' },
    ];
    expect(directory(rows).map((x) => x.label)).toEqual(['产品需求', '技术设计', '已废弃']);
    expect(rows[0]).toBe(source);
  });

  it('resolves encoded relative paths only within the same repository', () => {
    const target = { ...source, id: 'doc_b', path: '设计 方案.md' };
    const rows = [{ ...target, repository: '' }, target];
    expect(documentTarget('../设计%20方案.md', source, rows)).toBe(target);
    for (const link of [
      '//external.test/设计%20方案.md',
      'https://external.test',
      '%ff',
      '#unknown',
    ]) {
      expect(documentTarget(link, source, [source, ...rows])).toBeUndefined();
    }
  });

  it('counts each work item only once across the document and sections', () => {
    expect(
      linkedTasks({
        info: source,
        markdown: '## 条件',
        history: [source],
        reviews: [],
        sections: [{ line: 1, status: 'review', decision: '', workItemIds: ['wit_1', 'wit_2'] }],
      }),
    ).toEqual(['wit_1', 'wit_2']);
  });
});
