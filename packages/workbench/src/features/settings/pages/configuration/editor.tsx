import type { ConfigEntry, ConfigIndex, ConfigPreview } from '@solomast/api-client';
import { useState } from 'react';
import { Button } from '../../../../shared/components/ui/button';
import { Modal } from '../../../../shared/components/ui/dialog-shells';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { type Draft, muted, policies, rowsAt, scopeName } from './catalog';
import { Difference } from './compare';
import { EntryFields, History } from './entry-fields';
import { message, useChange } from './use-configuration';

export function Editor({
  data,
  draft,
  close,
}: {
  data: ConfigIndex;
  draft: Draft;
  close: () => void;
}) {
  const { review, row } = draft;
  const [entry, setEntry] = useState(draft.entry);
  const [history, setHistory] = useState(!!draft.history);
  const [preview, setPreview] = useState<ConfigPreview>();
  const [confirmReject, setConfirmReject] = useState(false);
  const mutation = useChange();
  const toast = useToastStore((s) => s.show);
  const isNew = !row && !review;
  const policy = entry.format === 'policy';
  const duplicate = isNew && rowsAt(data, entry, false).some((r) => r.name === entry.name);
  const pending = mutation.isPending;
  const stale = review && review.revision !== (row?.own?.revision ?? 0) + 1;
  const readOnly = !data.canManage;
  function submit(action: 'preview' | 'publish' | 'reject', e: ConfigEntry = entry) {
    mutation.mutate(
      {
        action,
        entry: e,
        baseRevision: row?.own?.revision ?? 0,
        preview: preview?.preview ?? '',
        reviewId: review?.id ?? '',
      },
      {
        onSuccess(result) {
          if (action === 'preview') {
            setEntry(e);
            setPreview(result);
            setHistory(false);
            return;
          }
          toast(action === 'reject' ? '已拒绝申请' : e.removed ? '已移除本级设置' : '已发布新版本');
          close();
        },
      },
    );
  }
  function dismiss() {
    if (!pending) close();
  }
  const title = isNew && !preview ? '新建配置' : policy ? policies[entry.name]?.label : entry.name;
  const project = data.projects.find((p) => p.id === entry.projectId)?.name;
  const location = [project, scopeName(entry, data.targets)].filter(Boolean).join(' / ');
  return (
    <Modal
      open
      onClose={dismiss}
      title={
        history
          ? draft.inheritedHistory
            ? `继承来源的历史 · ${title}`
            : `变更历史 · ${title}`
          : (title ?? entry.name)
      }
      subtitle={location + (review ? ` · ${review.author}` : '')}
      className="[--sm-modal-width:720px]"
      footer={
        <>
          {review && data.canManage && (
            <Button
              className="mr-auto"
              variant="danger-outline"
              disabled={pending}
              onClick={() => (confirmReject ? submit('reject') : setConfirmReject(true))}
            >
              {confirmReject ? '确认拒绝' : '拒绝申请'}
            </Button>
          )}
          {!review && !preview && !history && !readOnly && row?.own && !row.own.entry.removed && (
            <Button
              className="mr-auto"
              variant="ghost"
              disabled={pending}
              onClick={() => submit('preview', { ...entry, removed: true, content: '' })}
            >
              {row.inherited ? '恢复继承' : '移除配置'}
            </Button>
          )}
          <Button
            variant="secondary"
            disabled={pending}
            onClick={() => {
              if (preview) {
                setPreview(undefined);
                setEntry({ ...entry, removed: false, ...(entry.removed ? draft.entry : {}) });
                mutation.reset();
                return;
              }
              dismiss();
            }}
          >
            {preview ? '返回' : '关闭'}
          </Button>
          {!history && !readOnly && (
            <Button
              disabled={pending || duplicate || !entry.name || !!stale}
              onClick={() => submit(preview ? 'publish' : 'preview')}
            >
              {pending ? '处理中…' : preview ? (review ? '批准并发布' : '确认发布') : '预览变更'}
            </Button>
          )}
        </>
      }
    >
      <div className="space-y-4 text-[13px]">
        {history ? (
          <History
            draft={draft}
            canManage={!readOnly && !draft.inheritedHistory}
            restore={(e) => submit('preview', e)}
          />
        ) : preview || review ? (
          <>
            <Difference
              title={entry.removed ? (row?.inherited ? '恢复继承' : '移除本级配置') : '变更内容'}
              before={row?.effective}
              after={entry.removed ? row?.inherited : entry}
            />
            {preview && (
              <div className="space-y-2">
                <p className="font-medium">影响范围</p>
                {!preview.impacts.length && <p className={muted}>当前范围还没有登记服务。</p>}
                {preview.impacts.map((i) => (
                  <div
                    key={i.serviceId}
                    className="flex flex-wrap justify-between gap-2 border-b border-[var(--sm-hairline)] py-2"
                  >
                    <span>
                      {i.environment} / {i.service}
                    </span>
                    <span className={muted}>
                      {!i.changed ? '保持不变' : policy ? '策略更新' : '配置更新'}
                    </span>
                  </div>
                ))}
                <p className={muted}>
                  {policy
                    ? policies[entry.name]?.hint
                    : '监听中的应用将在下次检查时收到新版本。文件交付需重新拉取，发布不会自动重启服务。'}
                </p>
              </div>
            )}
          </>
        ) : (
          <EntryFields entry={entry} draft={draft} readOnly={readOnly} update={setEntry} />
        )}
        {stale && <p role="alert">申请基于旧版本，请拒绝后让 Agent 重新提交。</p>}
        {duplicate && <p role="alert">已有同名配置，请在列表中选择编辑或覆盖。</p>}
        {mutation.error && (
          <p role="alert" className="text-[var(--sm-tint-coral-fg)]">
            {message(mutation.error)}
          </p>
        )}
      </div>
    </Modal>
  );
}
