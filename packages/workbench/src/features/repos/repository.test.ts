import { ApiClientError, type GitBlob, type GitCommit } from '@solomast/api-client';
import { describe, expect, it } from 'vitest';
import { webCommit } from './api/commit';
import { repoKey } from './api/reader';
import { errorText } from './components/common';
import { compareHistory } from './components/comparison';
import { splitPatch } from './components/diff';
import { breadcrumbs, parseComparison, repoSearch, target } from './navigation';

const person = { name: 'dev', email: '', when: '2026-01-01T00:00:00Z' };
function commit(oid: string, ...parents: string[]): GitCommit {
  return { oid, parents, author: person, committer: person, subject: '', body: '' };
}
describe('repository data and URL adapters', () => {
  it('keeps anonymous requests and links separate even for identical names', () => {
    const scope = { mode: 'public', workspaceId: 'w', name: 'demo' } as const;
    expect(repoKey(scope)).toEqual(['public', 'repos', 'w', 'demo']);
    expect(repoKey({ mode: 'workspace', workspaceId: 'w', repositoryId: 'demo' })).toEqual([
      'w',
      'repos',
      'demo',
    ]);
    expect(target(scope, 'commits', { commit: 'abc' })).toEqual({
      to: '/public/repos/$workspaceId/$name',
      params: { workspaceId: 'w', name: 'demo' },
      search: { tab: 'commits', commit: 'abc' },
    });
  });
  it('retains literal paths and normalizes search fields without accepting write modes', () => {
    expect(breadcrumbs('文档/a+b #1/%file')).toEqual([
      { name: '文档', path: '文档' },
      { name: 'a+b #1', path: '文档/a+b #1' },
      { name: '%file', path: '文档/a+b #1/%file' },
    ]);
    expect(breadcrumbs('')).toEqual([]);
    expect(repoSearch.parse({ view: 'edit', tab: 'settings', ref: 123, line: '41' })).toEqual({
      ref: '123',
      line: 41,
    });
    expect(parseComparison('release/1.2...main')).toEqual({
      base: 'release/1.2',
      head: 'main',
      mode: 'three-dot',
    });
    expect(parseComparison('a..b')?.mode).toBe('two-dot');
    expect(parseComparison('main')).toBeUndefined();
  });
  it('pins edits and deletions to the viewed head and blob', () => {
    const blob: GitBlob = {
      path: 'a',
      oid: 'old',
      commitOid: 'start',
      content: 'original',
      binary: false,
      truncated: false,
      size: 8,
    };
    const windows = { ...blob, content: 'one\r\ntwo\r\n' };
    expect(
      webCommit(
        { kind: 'update', path: 'a', blob: windows, head: 'start' },
        'main',
        'a',
        'one\nnew\n',
        'edit',
      ).operations[0]?.content,
    ).toBe('one\r\nnew\r\n');
    for (const kind of ['update', 'delete'] as const) {
      const request = webCommit(
        { kind, path: 'a', blob, head: 'start' },
        'topic',
        'a',
        'new',
        'change',
      );
      expect(request.expectedHeadOid).toBe('start');
      expect(request.operations[0]).toMatchObject({ kind, path: 'a', expectedBlobOid: 'old' });
      expect(request.operations[0]?.content).toBe(kind === 'update' ? 'new' : undefined);
    }
    expect(
      webCommit({ kind: 'upload', path: 'a' }, 'main', 'a', 'AP8=', 'binary').operations[0],
    ).toMatchObject({ kind: 'create', content: 'AP8=', encoding: 'base64' });
    expect(
      errorText(new ApiClientError({ status: 409, code: 'REF_CHANGED', message: 'changed' })),
    ).toContain('刷新');
  });
  it('counts only unique ancestors across merges and defers incomplete counts', () => {
    const items = [
      commit('H', 'common', 'feature'),
      commit('B', 'common'),
      commit('feature', 'common'),
    ];
    expect(compareHistory('B', 'H', items)).toMatchObject({
      complete: true,
      ahead: 2,
      behind: 1,
      commits: [items[0], items[2]],
    });
    expect(compareHistory('B', 'H', items.slice(0, 2)).complete).toBe(false);
    expect(compareHistory('H', 'H', [])).toMatchObject({ complete: true, ahead: 0, behind: 0 });
  });
  it('splits quoted paths and maintains both hunk counters without coloring file headers', () => {
    const patch = [
      'diff --git "a/a b" "b/a b"',
      '--- a/a b',
      '+++ b/a b',
      '@@ -12,2 +20,2 @@',
      '-old',
      '+new',
      ' same',
      '@@ -31 +52 @@',
      '+end  ',
      'diff --git a/x b/x',
      'Binary files differ',
    ].join('\n');
    const parts = splitPatch(patch);
    expect(parts).toHaveLength(2);
    expect(parts[0]?.[2]?.tone).toBe('');
    expect(parts[0]?.[4]).toMatchObject({ oldLine: 12, newLine: undefined });
    expect(parts[0]?.[6]).toMatchObject({ oldLine: 13, newLine: 21 });
    expect(parts[0]?.[8]).toMatchObject({ text: '+end  ', newLine: 52 });
  });
});
