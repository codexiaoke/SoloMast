import { isMap, isScalar, isSeq, type YAMLMap } from 'yaml';
import type { ComposeService } from './template-code';

export function setting(map: YAMLMap, key: string) {
  const value = map.get(key, true);
  return isScalar(value) ? String(value.value ?? '') : '';
}

// Patch only the requested scalar so comments, quoting and unrelated commands survive form edits.
export function setSetting(text: string, map: YAMLMap, key: string, value: string) {
  const current = map.get(key, true);
  const field = map.items.find((it) => isScalar(it.key) && it.key.value === key);
  const raw = key === 'retries' && /^[1-9]\d*$/.test(value) ? value : JSON.stringify(value);
  if (field && isScalar(field.key) && field.key.range && isScalar(current) && current.range) {
    const [start, end] = current.range;
    if (value) return text.slice(0, start) + raw + text.slice(end);
    let from = field.key.range[0];
    let to = end;
    if (map.flow) {
      const comma = text.slice(end).match(/^[ \t]*,[ \t]*/);
      if (comma) to += comma[0].length;
      else from -= text.slice(0, from).match(/,[ \t]*$/)?.[0].length ?? 0;
    } else if (/^[ \t]*\r?\n/.test(text.slice(end))) {
      from = text.lastIndexOf('\n', from - 1) + 1;
      to = text.indexOf('\n', end) + 1;
    }
    return text.slice(0, from) + text.slice(to);
  }
  if (field || !value || !map.range) return text;
  const at = map.range[0];
  if (map.flow) return `${text.slice(0, at + 1)}${key}: ${raw}, ${text.slice(at + 1)}`;
  const indent = text.slice(text.lastIndexOf('\n', at - 1) + 1, at);
  const newline = text.includes('\r\n') ? '\r\n' : '\n';
  return `${text.slice(0, at)}${key}: ${raw}${newline}${indent}${text.slice(at)}`;
}

export function bindings(service: ComposeService) {
  const ports = service.node.get('ports', true);
  if (!isSeq(ports)) return [];
  return ports.items.flatMap((item) => {
    if (!isScalar(item) || !item.range || typeof item.value !== 'string') return [];
    const match = item.value.match(
      /^(?:(127\.0\.0\.1|0\.0\.0\.0):)?(\d+|\$\{\w+(?::-\d+)?\}):(\d+)(\/(?:tcp|udp))?$/,
    );
    if (!match) return [];
    const [from, to] = item.range;
    const [, scope, host, target, protocol] = match;
    return [
      {
        scope: scope ?? '0.0.0.0',
        host: host ?? '',
        target: target + (protocol ?? ''),
        replace(text: string, address: string) {
          return (
            text.slice(0, from) +
            JSON.stringify(`${address}:${host}:${target}${protocol ?? ''}`) +
            text.slice(to)
          );
        },
      },
    ];
  });
}

function invalidRuntime(node: YAMLMap) {
  const health = node.get('healthcheck', true);
  if (isMap(health)) {
    const retries = setting(health, 'retries');
    if (retries && !retries.includes('$') && !/^[1-9]\d*$/.test(retries))
      return '失败重试次数应为正整数。';
    for (const k of ['interval', 'timeout']) {
      const time = setting(health, k);
      if (time && !time.includes('$') && !/^(?:\d+(?:\.\d+)?(?:ns|us|µs|ms|s|m|h))+$/.test(time))
        return '健康检查时间需要带单位，例如 10s 或 1m。';
    }
  }
  const name = setting(node, 'container_name');
  if (name && !name.includes('$') && !/^[a-z0-9][a-z0-9_-]{0,62}$/.test(name))
    return '容器名须以小写字母或数字开头，可包含短横线和下划线，最多 63 位。';
  const cpu = setting(node, 'cpus');
  if (
    cpu &&
    !cpu.includes('$') &&
    (!/^(0|[1-9]\d{0,3})(\.\d{1,3})?$/.test(cpu) || Number(cpu) < 0.01 || Number(cpu) > 1024)
  )
    return 'CPU 上限为 0.01 至 1024 核，最多三位小数。';
  const memory = setting(node, 'mem_limit');
  if (memory && !memory.includes('$')) {
    const match = memory.match(/^([1-9]\d{0,6})([mg])b?$/i);
    const size = Number(match?.[1]) * (match?.[2]?.toLowerCase() === 'g' ? 1024 : 1);
    if (!match || size < 6 || size > 1048576)
      return '内存上限需带单位，如 512m 或 1g，范围为 6 MiB 至 1 TiB。';
  }
}

export function runtimeProblem(services: ComposeService[]) {
  const names = new Set<string>();
  for (const { node, name } of services) {
    const error = invalidRuntime(node);
    if (error) return `${name} · ${error}`;
    const custom = setting(node, 'container_name');
    if (custom && names.has(custom)) return `${name} · 容器名已被其他服务使用。`;
    names.add(custom);
  }
}
