import { useState } from 'react';
import { isMap, type YAMLMap } from 'yaml';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { bindings, setSetting, setting } from './runtime-model';
import { field, muted } from './store';
import type { ComposeService } from './template-code';

const policies = [
  { id: 'unless-stopped', label: '自动重启，手动停止后除外' },
  { id: 'always', label: '始终重启' },
  { id: 'on-failure', label: '仅异常退出时重启' },
  { id: 'no', label: '不自动重启' },
];
const scopes = [
  { id: '127.0.0.1', label: '仅本机 · 127.0.0.1' },
  { id: '0.0.0.0', label: '所有网卡 · 0.0.0.0' },
];

export function RuntimeFields({
  services,
  text,
  change,
  params,
}: {
  services: ComposeService[];
  text: string;
  change: (value: string) => void;
  params: Record<string, string>;
}) {
  const [selected, select] = useState('');
  const service = services.find((s) => s.name === selected) ?? services[0];
  if (!service) return <p className={muted}>请先在「Compose 编辑」修复配置，再调整运行设置。</p>;
  const { node, name } = service;
  const ports = bindings(service);
  const restart = setting(node, 'restart') || 'no';
  const health = node.get('healthcheck', true);
  function input(map: YAMLMap, key: string, label: string, placeholder: string, tip?: string) {
    const value = setting(map, key);
    const param = value.includes('${');
    return (
      <div className="min-w-0 space-y-1.5">
        <label htmlFor={`runtime-${key}`}>{label}</label>
        <input
          id={`runtime-${key}`}
          className={field}
          value={value}
          readOnly={param}
          autoComplete="off"
          placeholder={placeholder}
          onChange={(e) => change(setSetting(text, map, key, e.target.value))}
        />
        {(tip || param) && (
          <p className={muted}>{param ? '由模板参数控制，请在基础配置中修改。' : tip}</p>
        )}
      </div>
    );
  }
  return (
    <div className="space-y-4 [&_.sm-field-trigger.w-full]:h-10 [&_input]:h-10">
      <div className="flex flex-wrap items-center justify-between gap-2">
        {services.length > 1 ? (
          <PopoverSelect
            ariaLabel="配置服务"
            prefixLabel="服务"
            value={name}
            options={services.map((s) => ({ id: s.name, label: s.name }))}
            onChange={select}
          />
        ) : (
          <h3 className="font-semibold">服务 · {name}</h3>
        )}
        <span className={`${muted} sm-mono break-all`}>{setting(node, 'image')}</span>
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        {input(
          node,
          'container_name',
          '容器名称',
          '留空自动生成',
          '自定义名称需在这台设备上唯一。',
        )}
        <div className="space-y-1.5">
          <span>重启策略</span>
          {restart.includes('$') ? (
            <p className={field}>{restart}</p>
          ) : (
            <PopoverSelect
              fullWidth
              ariaLabel="重启策略"
              value={restart}
              options={policies}
              onChange={(v) => change(setSetting(text, node, 'restart', v))}
            />
          )}
        </div>
        {input(
          node,
          'cpus',
          'CPU 上限（核）',
          '不限，例如 0.5',
          '填写 0.5 表示最多使用半个 CPU 核心。',
        )}
        {input(
          node,
          'mem_limit',
          '容器内存上限',
          '不限，例如 512m 或 1g',
          '包含应用进程与缓存，请为进程预留空间。',
        )}
      </div>
      <div className="space-y-3 border-t border-[var(--sm-hairline)] pt-4">
        <h3 className="font-semibold">端口访问</h3>
        {!ports.length && (
          <p className={muted}>
            {node.has('ports')
              ? '监听地址由模板控制，请检查基础配置或 Compose 文件。'
              : '仅容器网络，未向主机发布端口。'}
          </p>
        )}
        {ports.map((port) => {
          const label = port.host.replace(/\$\{(\w+)(?::-\d+)?\}/, (v, k) => params[k] ?? v);
          return (
            <div
              key={port.host + port.target}
              className="grid items-center gap-2 sm:grid-cols-2 sm:gap-4"
            >
              <span>
                主机 {label} → 容器 {port.target}
              </span>
              <PopoverSelect
                fullWidth
                ariaLabel={`端口 ${label} 访问范围`}
                value={port.scope}
                options={scopes}
                onChange={(addr) => change(port.replace(text, addr))}
              />
            </div>
          );
        })}
        {ports.some((p) => p.scope === '0.0.0.0') && (
          <p className="text-xs text-[var(--sm-tint-amber-fg)]">
            其他设备可能直接访问该端口，请核对防火墙和访问密码。
          </p>
        )}
      </div>
      {isMap(health) && (
        <div className="space-y-3 border-t border-[var(--sm-hairline)] pt-4">
          <h3 className="font-semibold">健康检查</h3>
          <div className="grid gap-3 sm:grid-cols-3">
            {input(health, 'interval', '检查间隔', '例如 10s')}
            {input(health, 'timeout', '单次超时', '例如 3s')}
            {input(health, 'retries', '失败重试次数', '使用默认值')}
          </div>
        </div>
      )}
    </div>
  );
}
