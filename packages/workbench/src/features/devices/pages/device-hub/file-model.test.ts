import { describe, expect, it } from 'vitest';
import {
  absolute,
  copyName,
  decode,
  encode,
  join,
  parent,
  parseLocation,
  sortedRows,
  validName,
} from './file-model';

describe('device file manager', () => {
  it('constrains paths and counts filesystem bytes', () => {
    expect(parseLocation('/srv/solomast/', false)).toBe('');
    expect(parseLocation('/srv/solomast/文档/', false)).toBe('文档');
    expect(join('', 'dot.env')).toBe('dot.env');
    for (const path of [
      '../a',
      '/etc',
      '/srv/solomast2/x',
      'path/./a',
      '/srv/solomast/../test',
      'ab\\cd',
    ])
      expect(parseLocation(path, false)).toBeNull();
    expect(validName('你'.repeat(86))).toBe(false);
  });
  it('separates absolute host paths from relative restricted paths', () => {
    expect(parseLocation('/', true)).toBe('/');
    expect(parseLocation('/var/www/', true)).toBe('/var/www');
    expect(parseLocation('srv', true)).toBe('/srv');
    for (const path of ['', '//etc', '/a/../x', '/a/./x', '/a//b', 'a\\b'])
      expect(parseLocation(path, true)).toBeNull();
    expect(absolute('/')).toBe('/');
    expect(absolute('')).toBe('/srv/solomast');
    expect(absolute(join('/', 'abc'))).toBe('/abc');
    expect(parent('/abc')).toBe('/');
    expect(parent('abc')).toBe('');
  });
  it('displays the headless root while sending only relative paths to the device', () => {
    const root = '/home/test/.config/solomast/device-files';
    expect(absolute('', root)).toBe(root);
    expect(absolute('资料/demo.txt', root)).toBe(`${root}/资料/demo.txt`);
    expect(parseLocation(`${root}/资料`, false, root)).toBe('资料');
    expect(parseLocation(root, false, root)).toBe('');
    for (const path of [`${root}2/data`, `${root}/../device-state`, '/srv/solomast']) {
      expect(parseLocation(path, false, root)).toBeNull();
    }
  });
  it('retains dotfile names and file extensions on duplicate', () => {
    expect(copyName('x.txt', new Set(['x 副本.txt']))).toBe('x 副本 2.txt');
    expect(copyName('.env', new Set())).toBe('.env 副本');
  });
  it('sorts numbers numerically without moving directories below files', () => {
    const rows = ['2', '11', '3'].map((detail, i) => ({
      detail,
      value: i === 2 ? 'dir' : 'file',
      name: `Test${i}`,
      extra: '',
      allowed: true,
    }));
    expect(sortedRows(rows, 'test', 'detail', true).map((r) => r.detail)).toEqual(['3', '11', '2']);
    expect(sortedRows(rows, 'ST1', 'name', false)).toHaveLength(1);
  });
  it('preserves arbitrary bytes across the upload boundary', () => {
    const binary = Uint8Array.from({ length: 36001 }, (_, i) => i % 256);
    expect(decode(encode(binary))).toEqual(binary);
  });
});
