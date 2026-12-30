import { Badge } from './badge';
import { Button } from './button';
import { SurfaceCard } from './surface-card';

export interface NotConnectedStateProps {
  /** Page or module title, e.g. "审批中心暂未接入". */
  title: string;
  /** Concise plain-language note about what this area is reserved for. */
  description?: string;
  /** Optional quick action navigating to a connected module. */
  actionLabel?: string;
  onAction?: () => void;
}

/** Clean, empty placeholder for views whose backend capabilities have not been built yet. */
export function NotConnectedState({
  title,
  description = '当前模块尚未接入后端，后续版本将逐步开放。',
  actionLabel,
  onAction,
}: NotConnectedStateProps) {
  return (
    <SurfaceCard className="flex flex-col items-center justify-center gap-2.5 py-14 text-center">
      <Badge tone="neutral">未接入</Badge>
      <h2 className="text-[15px] font-semibold text-[var(--sm-text)]">{title}</h2>
      <p className="max-w-md text-[12.5px] leading-[1.6] text-[var(--sm-text-muted)]">
        {description}
      </p>
      {actionLabel && onAction ? (
        <Button variant="secondary" size="sm" onClick={onAction} className="mt-1.5">
          {actionLabel}
        </Button>
      ) : null}
    </SurfaceCard>
  );
}
