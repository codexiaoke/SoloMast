import { isApiClientError } from '@solomast/api-client';
import { type ReactNode, useId, useState } from 'react';
import { Button } from '../../../shared/components/ui/button';
import { Modal } from '../../../shared/components/ui/dialog-shells';
import { useRepoAction } from '../api/management';
import { errorText } from './common';
import { useMemberRepo } from './repository';

export function Field({
  label,
  value,
  set,
  multi = false,
  hint,
  limit,
  error,
}: {
  label: string;
  value: string;
  set: (v: string) => void;
  multi?: boolean;
  hint?: string;
  limit?: number;
  error?: string;
}) {
  const id = useId();
  const props = {
    id,
    value,
    placeholder: hint,
    maxLength: limit,
    'aria-label': label,
    'aria-invalid': !!error,
    className: 'repo-field w-full aria-invalid:border-[var(--sm-danger-solid)]',
  };
  return (
    <label htmlFor={id} className="block space-y-1">
      <span className="repo-sub">{label}</span>
      {multi ? (
        <textarea {...props} rows={4} onChange={(e) => set(e.target.value)} />
      ) : (
        <input {...props} onChange={(e) => set(e.target.value)} />
      )}
      {error && <span className="repo-error">{error}</span>}
    </label>
  );
}

export function Toggle({
  checked,
  set,
  children,
}: {
  checked: boolean;
  set: (v: boolean) => void;
  children: ReactNode;
}) {
  return (
    <label className="flex cursor-pointer items-center gap-2 min-h-6">
      <input
        type="checkbox"
        checked={checked}
        onChange={(e) => set(e.target.checked)}
        className="size-4 shrink-0 cursor-pointer appearance-none rounded border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] checked:bg-[var(--sm-focus-ring)] checked:shadow-[inset_0_0_0_3px_var(--sm-bg-stage)]"
      />
      {children}
    </label>
  );
}

export function Failure({ error }: { error: unknown }) {
  if (!error) return null;
  const files = isApiClientError(error) ? error.details.conflictFiles : undefined;
  return (
    <div role="alert" className="repo-error">
      {errorText(error)}
      {Array.isArray(files) &&
        files.map(
          (file) =>
            typeof file === 'string' && (
              <div key={file} className="sm-mono">
                {file}
              </div>
            ),
        )}
    </div>
  );
}

type Action = { isPending: boolean; error: unknown; mutate: () => void };
export function ActionModal({
  title,
  close,
  action,
  children,
  disabled,
  danger,
  submit = '确认',
}: {
  title: string;
  close: () => void;
  action: Action;
  children: ReactNode;
  disabled?: boolean;
  danger?: boolean;
  submit?: string;
}) {
  return (
    <Modal
      open
      title={title}
      onClose={() => {
        if (!action.isPending) close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={action.isPending} onClick={close}>
            取消
          </Button>
          <Button
            variant={danger ? 'danger-outline' : 'primary'}
            disabled={disabled || action.isPending}
            onClick={() => action.mutate()}
          >
            {action.isPending ? '提交中…' : submit}
          </Button>
        </>
      }
    >
      <div className="repo-stack text-[13px]">
        <fieldset className="repo-stack" disabled={action.isPending}>
          {children}
        </fieldset>
        <Failure error={action.error} />
      </div>
    </Modal>
  );
}

export function Confirm({
  label,
  children,
  run,
  danger = true,
}: {
  label: string;
  children: ReactNode;
  run: () => Promise<unknown>;
  danger?: boolean;
}) {
  const [open, set] = useState(false);
  const { scope } = useMemberRepo();
  const action = useRepoAction(scope, run, () => set(false));
  return (
    <>
      <Button
        size="sm"
        variant={danger ? 'danger-outline' : 'secondary'}
        disabled={action.isPending}
        onClick={() => {
          action.reset();
          set(true);
        }}
      >
        {label}
      </Button>
      {open && (
        <ActionModal
          title={label}
          close={() => set(false)}
          submit={label}
          danger={danger}
          action={action}
        >
          {children}
        </ActionModal>
      )}
    </>
  );
}
