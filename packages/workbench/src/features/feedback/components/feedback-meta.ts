import type { FeedbackCategory, FeedbackSource, FeedbackStatus } from '@solomast/api-client';
import type { SemanticTone } from '../../../shared/components/ui/badge';

export const CATEGORY_LABELS: Record<FeedbackCategory, string> = {
  bug: '缺陷故障',
  feature: '功能建议',
  ux: '体验优化',
  other: '其他反馈',
};

export const CATEGORY_TONES: Record<FeedbackCategory, SemanticTone> = {
  bug: 'error',
  feature: 'accent',
  ux: 'warn',
  other: 'neutral',
};

export const STATUS_LABELS: Record<FeedbackStatus, string> = {
  triage: '待分诊',
  planned: '已规划',
  in_progress: '开发中',
  shipped: '已上线',
  closed: '已关闭',
  duplicate: '已合并',
};

export const STATUS_TONES: Record<FeedbackStatus, SemanticTone> = {
  triage: 'warn',
  planned: 'accent',
  in_progress: 'accent',
  shipped: 'ok',
  closed: 'neutral',
  duplicate: 'neutral',
};

export const SOURCE_LABELS: Record<FeedbackSource, string> = {
  public_portal: '公开反馈页',
  manual: '手动录入',
  open_api: '开放 API',
};

export const CATEGORY_OPTIONS: Array<{ id: FeedbackCategory; label: string }> = [
  { id: 'bug', label: '缺陷故障' },
  { id: 'feature', label: '功能建议' },
  { id: 'ux', label: '体验优化' },
  { id: 'other', label: '其他反馈' },
];

export const STATUS_OPTIONS: Array<{ id: FeedbackStatus; label: string }> = [
  { id: 'triage', label: '待分诊' },
  { id: 'planned', label: '已规划' },
  { id: 'in_progress', label: '开发中' },
  { id: 'shipped', label: '已上线' },
  { id: 'closed', label: '已关闭' },
  { id: 'duplicate', label: '已合并' },
];

export function formatRelativeTime(iso: string) {
  const diffSec = Math.round((Date.now() - Date.parse(iso)) / 1000);
  if (!Number.isFinite(diffSec)) return iso;
  if (diffSec < 60) return '刚刚';
  if (diffSec < 3600) return `${Math.floor(diffSec / 60)} 分钟前`;
  if (diffSec < 86400) return `${Math.floor(diffSec / 3600)} 小时前`;
  if (diffSec < 86400 * 30) return `${Math.floor(diffSec / 86400)} 天前`;
  return iso.slice(0, 10);
}
