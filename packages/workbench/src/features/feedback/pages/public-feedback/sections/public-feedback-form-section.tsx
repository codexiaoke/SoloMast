import { useState } from 'react';
import { z } from 'zod';

import type { FeedbackItemRecord } from '../../../../../core/platform-store';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import type { PublicFeedbackInput } from '../../../api/use-feedback';

const publicFeedbackSchema = z.object({
  title: z.string().trim().min(5, '请用至少 5 个字简要描述你遇到的问题或建议'),
  detail: z.string().trim().min(8, '请补充复现步骤或使用场景（至少 8 个字）'),
});

const CATEGORY_OPTIONS = [
  { id: '缺陷反馈' as const, label: '缺陷反馈', description: '功能报错、异常状态或兼容性问题' },
  { id: '功能建议' as const, label: '功能建议', description: '希望在下一版本补充的新能力' },
  { id: '使用困惑' as const, label: '使用困惑', description: '配置说明不清或上手路径阻塞' },
];

export interface PublicFeedbackFormSectionProps {
  projectSlug: string;
  onSubmit: (input: PublicFeedbackInput) => void;
}

/** Anonymous login-free visitor feedback form with Zod inline validation. */
export function PublicFeedbackFormSection({
  projectSlug,
  onSubmit,
}: PublicFeedbackFormSectionProps) {
  const [category, setCategory] = useState<FeedbackItemRecord['category']>('缺陷反馈');
  const [title, setTitle] = useState('');
  const [detail, setDetail] = useState('');
  const [reporter, setReporter] = useState('');
  const [errors, setErrors] = useState<{ title?: string; detail?: string }>({});

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    const parsed = publicFeedbackSchema.safeParse({ title, detail });
    if (!parsed.success) {
      const flat = parsed.error.flatten().fieldErrors;
      setErrors({ title: flat.title?.[0], detail: flat.detail?.[0] });
      return;
    }
    onSubmit({
      projectSlug,
      category,
      title: parsed.data.title,
      detail: parsed.data.detail,
      reporter: reporter.trim(),
    });
    setTitle('');
    setDetail('');
    setReporter('');
    setErrors({});
  };

  return (
    <SurfaceCard className="space-y-4">
      <h2 className="text-[14px] font-semibold text-[var(--sm-text)]">匿名提交新反馈</h2>
      <form noValidate onSubmit={handleSubmit} className="space-y-3.5">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">反馈类型</span>
            <PopoverSelect
              ariaLabel="选择反馈类型"
              value={category}
              options={CATEGORY_OPTIONS}
              onChange={setCategory}
            />
          </div>
          <div className="space-y-1.5">
            <label
              htmlFor="pub-reporter"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              称呼或邮箱（完全可选）
            </label>
            <input
              id="pub-reporter"
              type="text"
              value={reporter}
              onChange={(event) => setReporter(event.target.value)}
              placeholder="留空即保持完全匿名"
              className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-1.5 text-[12.5px] text-[var(--sm-text)] focus:border-[var(--sm-focus-ring)]"
            />
          </div>
        </div>

        <div className="space-y-1.5">
          <label
            htmlFor="pub-title"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            一句话问题或建议
          </label>
          <input
            id="pub-title"
            type="text"
            value={title}
            onChange={(event) => {
              setTitle(event.target.value);
              if (errors.title) setErrors((prev) => ({ ...prev, title: undefined }));
            }}
            placeholder="例如：导出月度统计报表时日期筛选器偶发重置"
            className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12.5px] text-[var(--sm-text)] focus:border-[var(--sm-focus-ring)]"
          />
          {errors.title ? (
            <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{errors.title}</p>
          ) : null}
        </div>

        <div className="space-y-1.5">
          <label
            htmlFor="pub-detail"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            详细说明
          </label>
          <textarea
            id="pub-detail"
            rows={3}
            value={detail}
            onChange={(event) => {
              setDetail(event.target.value);
              if (errors.detail) setErrors((prev) => ({ ...prev, detail: undefined }));
            }}
            placeholder="补充操作步骤、预期结果或期望改进点…"
            className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12.5px] text-[var(--sm-text)] focus:border-[var(--sm-focus-ring)]"
          />
          {errors.detail ? (
            <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{errors.detail}</p>
          ) : null}
        </div>

        <div className="flex justify-end">
          <Button variant="primary" size="md" type="submit">
            提交并生成专属查询码
          </Button>
        </div>
      </form>
    </SurfaceCard>
  );
}
