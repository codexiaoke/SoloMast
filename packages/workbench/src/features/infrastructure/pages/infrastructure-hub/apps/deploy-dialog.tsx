import type { AppRelease, AppResult, AppStoreIndex } from '@solomast/api-client';
import { useMemo, useState } from 'react';
import {
  FileTextIcon,
  ServerIcon,
  SlidersIcon,
} from '../../../../../shared/components/icons/glyphs';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { ComposeEditor, Difference, mergeTemplate } from './compose-editor';
import { DeployBasic } from './deploy-basic';
import { invalidParameters, Resources } from './deploy-fields';
import { RuntimeFields } from './runtime-fields';
import { runtimeProblem } from './runtime-model';
import {
  type Draft,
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
  done: (id?: string) => void;
}) {
  const { instance: i, source } = draft;
  const current = i?.current;
  const [r, setRelease] = useState(draft.release);
  const [params, setParams] = useState(draft.params ?? current?.params ?? {});
  const [name, setName] = useState(i?.name ?? suggested(r.name, data.instances));
  const [deviceId, setDevice] = useState(
    i?.deviceId ??
      draft.deviceId ??
      data.devices.find((d) => !hostIssue(d))?.id ??
      data.devices[0]?.id ??
      '',
  );
  const device = data.devices.find((d) => d.id === deviceId);
  const [initial] = useState(
    () =>
      draft.compose ??
      (current
        ? mergeTemplate(current.release.compose, current.compose, draft.release.compose)
        : draft.release.compose),
  );
  const [compose, setCompose] = useState(initial ?? current?.compose ?? r.compose);
  const [conflict, setConflict] = useState(initial === null);
  const [preview, setPreview] = useState<AppResult>();
  const mutation = useStoreChange();
  const toast = useToastStore((s) => s.show);
  const busy = mutation.isPending;
  const [tab, setTab] = useState(i || draft.compose ? 'compose' : 'basic');
  const [openedEditor, setOpenedEditor] = useState(tab === 'compose');
  const { issue, services } = useMemo(() => readCompose(compose), [compose]);
  const runtimeError = runtimeProblem(services);
  const basicError = invalidParameters(r, params) || !name.trim();
  const versions = [...(source?.releases.filter((v) => v.app === r.app) ?? [])];
  if (current && !versions.some((v) => v.version === current.release.version))
    versions.push(current.release);
  if (!versions.some((v) => v.version === r.version)) versions.push(r);
  function select(next: AppRelease) {
    const merged = mergeTemplate(r.compose, compose, next.compose);
    setConflict(merged === null);
    if (merged === null) {
      setOpenedEditor(true);
      setTab('compose');
    }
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
          done(res.state === 'running' ? res.id : undefined);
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
              busy || basicError || !!hostIssue(device) || conflict || !!issue || !!runtimeError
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
            <div className="flex flex-wrap items-center justify-between gap-1 border-b border-[var(--sm-hairline)]">
              <div
                role="tablist"
                aria-label="安装配置"
                className="flex items-center gap-3 sm:gap-6"
              >
                {[
                  { id: 'basic', label: '基础配置', icon: ServerIcon },
                  { id: 'runtime', label: '运行设置', icon: SlidersIcon },
                  { id: 'compose', label: 'Compose 编辑', icon: FileTextIcon },
                ].map(({ id, label, icon: Icon }) => (
                  <button
                    key={id}
                    type="button"
                    role="tab"
                    aria-selected={tab === id}
                    className="flex cursor-pointer items-center gap-1.5 whitespace-nowrap border-b-2 border-transparent px-0.5 pb-3 text-xs text-[var(--sm-text-muted)] hover:text-[var(--sm-text)] aria-selected:border-[var(--sm-tint-indigo-fg)] aria-selected:font-semibold aria-selected:text-[var(--sm-text)] sm:text-[13px]"
                    onClick={() => {
                      if (id === 'compose') setOpenedEditor(true);
                      setTab(id);
                    }}
                  >
                    <span className="hidden sm:inline">
                      <Icon size={15} />
                    </span>
                    {label}
                  </button>
                ))}
              </div>
              {compose !== r.compose && (
                <span className={`${muted} hidden pb-3 sm:inline`}>已修改模板</span>
              )}
            </div>
            {tab === 'basic' && (
              <DeployBasic
                devices={data.devices}
                deviceId={deviceId}
                setDevice={setDevice}
                release={r}
                versions={versions}
                select={select}
                existing={!!i}
                locked={i?.locked}
                name={name}
                setName={setName}
                params={params}
                set={(k, v) => setParams((prev) => ({ ...prev, [k]: v }))}
              />
            )}
            {tab === 'runtime' && (
              <RuntimeFields
                services={services}
                text={compose}
                change={setCompose}
                params={Object.fromEntries(
                  r.parameters
                    .filter((p) => p.type !== 'secret')
                    .map((p) => [p.key, params[p.key] ?? p.default]),
                )}
              />
            )}
            {tab !== 'compose' && issue && (
              <p role="alert" className="text-[var(--sm-tint-coral-fg)]">
                请在「Compose 编辑」中检查配置。{issue.message}
              </p>
            )}
            {tab !== 'basic' && (basicError || hostIssue(device)) && (
              <p className="text-xs text-[var(--sm-tint-amber-fg)]">
                {basicError ? '请检查基础配置中的名称和参数。' : hostIssue(device)}
              </p>
            )}
            {runtimeError && (
              <p role="alert" className="text-xs text-[var(--sm-tint-coral-fg)]">
                {runtimeError}
              </p>
            )}
            {conflict && (
              <p role="alert" className="text-[var(--sm-tint-amber-fg)]">
                模板与本地修改有冲突，已保留编辑稿。请对照上游变更手动合并，或使用目标模板。
              </p>
            )}
            {openedEditor && (
              <div hidden={tab !== 'compose'}>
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
              </div>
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
