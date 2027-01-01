import type { LocalNetwork } from '@solomast/desktop-bridge';
import { Badge } from '../../../../shared/components/ui/badge';

const reasons = {
  single: '当前只有一条可用中继路径',
  sampling: '等待中继延迟样本',
  steady: '其他中继暂无明显优势',
  confirming: '正在确认其他中继的延迟是否持续更低',
  cooldown: '切换冷却中，当前中继故障时仍可换路',
  switched: '已切换到延迟更低的中继',
};

export function RouteStatus({ path }: { path: NonNullable<LocalNetwork['path']> }) {
  const quality =
    path.state === 'relay' && path.hops === 2 && path.relay ? path.quality : undefined;
  const label = {
    direct: 'P2P 直连',
    relay: '经中继',
    unreachable: '目标暂无路由，正在重试',
    unknown: '暂时无法读取路径',
  }[path.state];
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 pt-1">
      <Badge
        tone={path.state === 'direct' ? 'accent' : path.state === 'relay' ? 'neutral' : 'warn'}
      >
        {label}
        {path.relay && ` · ${path.relay}`}
      </Badge>
      {path.hops && <span>{path.hops} 跳</span>}
      {path.nextHopMs && <span>下一跳 {path.nextHopMs} ms</span>}
      <span className="text-[var(--sm-text-muted)]">
        路径变化 {new Date(path.changedAt).toLocaleString()} · 采样{' '}
        {new Date(path.sampledAt).toLocaleTimeString()}
      </span>
      {quality && (
        <span className="basis-full">
          {reasons[quality.reason]} · 本次连接因延迟切换 {quality.switches} 次
          {quality.reason !== 'single' &&
            quality.reason !== 'sampling' &&
            (quality.onward ? ' · 已计入中继到目标的路由代价' : ' · 仅比较本机到中继的往返时间')}
        </span>
      )}
    </div>
  );
}
