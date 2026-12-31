import type { AppRelease, AppResult, AppStoreIndex } from '@solomast/api-client';
import { useMemo, useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { ComposeEditor, Difference, mergeTemplate } from './compose-editor';
import { DeviceInfo, Parameters, Resources } from './deploy-fields';
import {
  type Draft,
  field,
  hostIssue,
  message,
  muted,
  stateName,
  suggested,
  useStoreChange,
} from './store';
import { readCompose } from './template-code';

export function DeployDialog({
  data,
  draft,
  close,
  done,
}: {
  data: AppStoreIndex;
  draft: Draft;
  close: () => void;
  done: () => void;
}) {
  const { instance: i, source } = draft;
  const current = i?.current;
  const [r, setRelease] = useState(draft.release);
  const [params, setParams] = useState(draft.params ?? current?.params ?? {});
  const [name, setName] = useState(i?.name ?? suggested(r.name, data.instances));
  const [deviceId, setDevice] = useState(
    i?.deviceId ?? data.devices.find((d) => !hostIssue(d))?.id ?? data.devices[0]?.id ?? '',
  );
  const device = data.devices.find((d) => d.id === deviceId);
  const initial =
    draft.compose ??
    (current
      ? mergeTemplate(current.release.compose, current.compose, draft.release.compose)
      : draft.release.compose);
  const [compose, setCompose] = useState(initial ?? current?.compose ?? r.compose);
  const [conflict, setConflict] = useState(initial === null);
  const [preview, setPreview] = useState<AppResult>();
  const mutation = useStoreChange();
  const toast = useToastStore((s) => s.show);
  const busy = mutation.isPending;
  const [tab, setTab] = useState(i || draft.compose ? 'compose' : 'basic');
  const { issue } = useMemo(() => readCompose(compose), [compose]);
  const versions = [...(source?.releases.filter((v) => v.app === r.app) ?? [])];
  if (current && !versions.some((v) => v.version === current.release.version))
    versions.push(current.release);
  if (!versions.some((v) => v.version === r.version)) versions.push(r);
  function select(next: AppRelease) {
    const merged = mergeTemplate(r.compose, compose, next.compose);
    setConflict(merged === null);
    if (merged === null) setTab('compose');
    if (merged !== null) setCompose(merged);
    // A publisher changing a field's type must not move a typed password into a public input.
    setParams((previous) =>
      Object.fromEntries(
        Object.entries(previous).filter(([key]) => {
          const field = next.parameters.find((p) => p.key === key);
          return !!field && field.type === r.parameters.find((p) => p.key === key)?.type;
        }),
      ),
    );
    setRelease(next);
    mutation.reset();
  }
  function submit() {
    mutation.mutate(
      {
        action: preview ? 'deploy' : 'preview',
        sourceId: source?.id ?? i?.sourceId,
        app: r.app,
        name: name.trim(),
        id: i?.id,
        generation: i?.generation,
        deviceId,
        version: r.version,
        compose,
        params: Object.fromEntries(
          r.parameters
            .filter((p) => preview || p.type !== 'secret')
            .map((p) => [p.key, params[p.key] ?? p.default]),
        ),
        proof: preview?.proof,
      },
      {
        onSuccess(res) {
          if (!preview) {
            setPreview(res);
            return;
          }
          toast(
            res.state === 'running'
              ? i
                ? '已重新部署'
                : '应用已启动'
              : `部署未完成 · ${stateName[res.state] ?? '请检查设备'}`,
          );
          done();
        },
      },
    );
  }
  const action = i ? '重新部署' : '安装';
  return (
    <Modal
      open
      className="[--sm-modal-width:820px]"
      title={`${preview ? '确认部署' : i ? '管理配置' : '安装应用'} · ${r.name}`}
      subtitle={`${source?.name ?? i?.sourceName} · ${r.category} · ${r.version}`}
      onClose={() => {
        if (!busy) close();
      }}
      footer={
        <>
          <Button
            variant="ghost"
            disabled={busy}
            onClick={() => (preview ? setPreview(undefined) : close())}
          >
            {preview ? '返回修改' : '取消'}
          </Button>
          <Button
            disabled={
              busy || !name.trim() || !compose.trim() || !!hostIssue(device) || conflict || !!issue
            }
            onClick={submit}
          >
            {busy ? (preview ? '正在部署…' : '正在检查…') : preview ? `确认${action}` : '预览部署'}
          </Button>
        </>
      }
    >
      <div className="space-y-4 text-[13px]">
        {preview ? (
          <>
            <p className="font-medium">
              {device?.name} / {name} · {r.version}
            </p>
            <Resources result={preview} />
            {i && (
              <p className={muted}>
                重新部署可能中断服务。已有命名卷会先停服备份，备份失败将暂停部署。历史配置无法恢复业务数据。
              </p>
            )}
            <Difference
              title="实际部署配置 · 凭证已隐藏"
              before={current ? rendered(current.compose, current.params) : ''}
              after={preview.preview}
            />
          </>
        ) : (
          <fieldset className="min-w-0 space-y-4" disabled={busy}>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <SegmentedControl
                ariaLabel="安装配置"
                value={tab}
                onChange={setTab}
                options={[
                  { id: 'basic', label: '基础配置' },
                  { id: 'compose', label: 'Compose 编辑' },
                ]}
              />
              {issue || conflict ? (
                <span className="text-xs text-[var(--sm-tint-coral-fg)]">请检查 Compose 配置</span>
              ) : compose !== r.compose ? (
                <span className={muted}>已修改模板</span>
              ) : null}
            </div>
            {tab === 'basic' && (
              <div className="space-y-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <p>{r.description}</p>
                  {r.website && (
                    <a
                      className="text-[var(--sm-tint-indigo-fg)] hover:underline"
                      href={r.website}
                      target="_blank"
                      rel="noreferrer"
                    >
                      官方网站 ↗
                    </a>
                  )}
                </div>
                <div className="grid gap-3 sm:grid-cols-2">
                  <div className="space-y-1.5">
                    <span>安装设备</span>
                    {i || !data.devices.length ? (
                      <p className={field}>{device?.name ?? i?.deviceId ?? '暂无可选设备'}</p>
                    ) : (
                      <PopoverSelect
                        fullWidth
                        ariaLabel="安装设备"
                        value={deviceId}
                        options={data.devices.map((d) => ({
                          id: d.id,
                          label: d.name || d.id,
                          description: hostIssue(d) || d.system,
                        }))}
                        onChange={setDevice}
                      />
                    )}
                  </div>
                  <div className="space-y-1.5">
                    <span>应用版本</span>
                    {versions.length > 1 && !i?.locked ? (
                      <PopoverSelect
                        fullWidth
                        ariaLabel="应用版本"
                        value={r.version}
                        options={versions.map((v) => ({ id: v.version, label: v.version }))}
                        onChange={(v) => {
                          const next = versions.find((t) => t.version === v);
                          if (next) select(next);
                        }}
                      />
                    ) : (
                      <p className={field}>
                        {r.version}
                        {i?.locked ? ' · 已锁定' : ''}
                      </p>
                    )}
                  </div>
                </div>
                <DeviceInfo device={device} release={r} />
                {r.notes && <p className={muted}>{r.notes}</p>}
                <label className="block space-y-1.5">
                  <span>实例名称</span>
                  <input
                    className={field}
                    value={name}
                    readOnly={!!i}
                    onChange={(e) => setName(e.target.value)}
                  />
                </label>
                <Parameters
                  release={r}
                  params={params}
                  set={(k, v) => setParams((prev) => ({ ...prev, [k]: v }))}
                  existing={!!i}
                />
              </div>
            )}
            {conflict && (
              <p role="alert" className="text-[var(--sm-tint-amber-fg)]">
                模板与本地修改有冲突，已保留编辑稿。请对照上游变更手动合并，或使用目标模板。
              </p>
            )}
            {tab === 'compose' && (
              <ComposeEditor
                key={r.version}
                current={current}
                issue={issue}
                disabled={busy}
                release={r}
                value={compose}
                change={(v) => {
                  setCompose(v);
                  setConflict(false);
                }}
              />
            )}
          </fieldset>
        )}
        {mutation.error && (
          <p role="alert" className="text-[var(--sm-tint-coral-fg)]">
            {message(mutation.error)}
          </p>
        )}
      </div>
    </Modal>
  );
}

function rendered(compose: string, params: Record<string, string>) {
  return compose.replace(
    /\$\{([\w]+)(?::-[^}]+)?\}/g,
    (_, k: string) => params[k] ?? `SM_REDACTED_${k}`,
  );
}
