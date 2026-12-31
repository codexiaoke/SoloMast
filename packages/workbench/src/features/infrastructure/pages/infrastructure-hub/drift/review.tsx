import type { DriftChange } from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { muted } from '../apps/store';
import { line, warn } from '../hosting/fields';
import { events, kinds, portSummary, type Row, short, states, time, tone } from './model';
import { Policy } from './policy';

export function Review({
  row: { item: i, host: h },
  busy,
  close,
  submit,
}: {
  row: Row;
  busy: boolean;
  close: () => void;
  submit: (c: DriftChange) => void;
}) {
  const navigate = useNavigate();
  const [preview, setPreview] = useState(false);
  const base = { id: i.id, revision: i.revision, deviceId: h.deviceId };
  const send = (action: DriftChange['action']) => submit({ ...base, action });
  const unknown = i.state === 'unknown';
  const file = i.kind !== 'docker';
  const changed = !!i.expected && i.actual !== i.expected;
  return (
    <Modal
      open
      title={i.name}
      onClose={() => {
        if (!busy) close();
      }}
      footer={
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="ghost" onClick={close} disabled={busy}>
            关闭
          </Button>
          {!unknown &&
            !i.protected &&
            (!i.expected ? (
              <>
                {i.state !== 'ignored' && (
                  <Button disabled={busy} variant="secondary" onClick={() => send('ignore')}>
                    忽略本次
                  </Button>
                )}
                <Button disabled={busy} onClick={() => send('enroll')}>
                  纳入配置管理
                </Button>
              </>
            ) : (
              changed &&
              (preview ? (
                <>
                  <Button disabled={busy} variant="secondary" onClick={() => setPreview(false)}>
                    返回对比
                  </Button>
                  <Button variant="danger-outline" disabled={busy} onClick={() => send('restore')}>
                    确认恢复
                  </Button>
                </>
              ) : (
                <>
                  {i.state !== 'deferred' && (
                    <Button disabled={busy} variant="ghost" onClick={() => send('defer')}>
                      暂缓
                    </Button>
                  )}
                  {i.writable && (
                    <Button disabled={busy} variant="secondary" onClick={() => setPreview(true)}>
                      预演恢复
                    </Button>
                  )}
                  <Button disabled={busy} onClick={() => send('adopt')}>
                    采纳实际值
                  </Button>
                </>
              ))
            ))}
        </div>
      }
    >
      <div className="space-y-4 text-[13px]">
        <div className="flex flex-wrap items-center gap-2">
          <Badge tone={tone(i.state)}>{states[i.state]}</Badge>
          <span>
            {[kinds[i.kind], h.name, i.project, i.environment].filter(Boolean).join(' · ')}
          </span>
          <Button
            variant="ghost"
            size="sm"
            disabled={busy}
            onClick={() =>
              void navigate({
                to: '/infrastructure',
                search: { tab: 'topology', resource: i.focus },
              })
            }
          >
            {h.deviceId === i.focus ? '查看设备拓扑' : '查看资源拓扑'}
          </Button>
        </div>
        <div className={muted}>
          发现于 {time(i.foundAt)} · 最近核对 {time(i.checkedAt)}
        </div>
        <dl className="space-y-2 rounded-[var(--sm-radius-lg)] bg-[var(--sm-bg-well)] p-3">
          <dt className="font-medium">{file ? '配置文件 SHA-256 摘要' : 'Docker 重启策略'}</dt>
          {[
            ['上次确认', i.confirmed],
            [i.version ? `当前期望 v${i.version}` : '当前期望', i.expected],
            [unknown ? '上次读数' : '实际值', i.actual],
          ].map(([title, value]) => (
            <div key={title} className="grid grid-cols-[108px_1fr] gap-2">
              <dt className={muted}>{title}</dt>
              <dd className="sm-mono break-all">{value || '尚无基准'}</dd>
            </div>
          ))}
          {portSummary(i) && <div>文件中的监听端口 · {portSummary(i)}</div>}
        </dl>
        {unknown ? (
          <p className={warn}>
            当前读数无法核实。请确认设备在线、应用管理已开启且资源仍可读取，再重新检查。
          </p>
        ) : i.protected ? (
          <p className={warn}>资源受保护、未运行或有变更尚未发布。请先检查原资源的状态。</p>
        ) : preview ? (
          <p className={warn}>
            仅将 {h.name} 上 {i.name} 的重启策略从 {i.actual} 恢复为 {i.expected}
            。不会启动、停止或重建容器。执行前会复核当前值，完成后重新读取验证。
          </p>
        ) : (
          <>
            {!i.expected ? (
              <p>
                接入后以这次读数建立本机基准，默认由你确认后续变化。不会修改设备或接管服务生命周期。
              </p>
            ) : (
              changed && (
                <p>
                  采纳只更新这台设备的这项基准，不修改发布模板或重启服务。下次发布新版本时以发布记录为准。
                </p>
              )
            )}
            {file && (
              <p className={muted}>
                文件正文保留在设备上。需要恢复时，请在原管理入口重新发布或在设备上还原文件，再点击「立即检查」。
              </p>
            )}
            {i.failures > 0 && (
              <p className={warn}>
                已连续 {i.failures} 次未能验证恢复结果。
                {i.failures >= 3 ? '自动维护已停止，请手动核实。' : ''}
              </p>
            )}
            {i.expected && (
              <Policy
                item={i}
                enabled={h.enabled}
                busy={busy}
                save={(policy) => submit({ ...base, action: 'policy', ...policy })}
              />
            )}
          </>
        )}
        <div className={line}>
          <h3 className="mb-2 font-medium">最近记录</h3>
          {i.history.map((e) => (
            <div
              key={e.at + e.action + e.version}
              className={`${muted} flex flex-wrap justify-between gap-1 py-1`}
            >
              <span>
                {events[e.action] ?? e.action} · {e.version ? `v${e.version} · ` : ''}
                {short(e.actual)}
              </span>
              <span title={e.actor}>
                {e.actor ? `…${e.actor.slice(-7)} · ` : ''}
                {time(e.at)}
              </span>
            </div>
          ))}
        </div>
      </div>
    </Modal>
  );
}
