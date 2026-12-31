import { z } from 'zod';
export function integerInRange(text: string, min: number, max: number) {
  return z
    .string()
    .regex(/^\d+$/)
    .transform(Number)
    .pipe(z.number().int().min(min).max(max))
    .safeParse(text).success;
}
export const repoFields = {
  name: z
    .string()
    .trim()
    .refine(
      (v) =>
        /^[a-z0-9][a-z0-9._-]{0,62}$/.test(v) &&
        !v.includes('..') &&
        !v.endsWith('.') &&
        !v.endsWith('.git'),
      '请用小写字母或数字开头，可包含点、短横线和下划线，最多 63 位。',
    ),
  description: z.string().max(1000, '描述最多 1000 字'),
  defaultBranch: z
    .string()
    .trim()
    .refine(
      (v) =>
        /^[A-Za-z0-9_][A-Za-z0-9_./-]{0,126}$/.test(v) &&
        !v.includes('..') &&
        !v.endsWith('.') &&
        v !== 'HEAD' &&
        v.split('/').every((p) => p && !p.startsWith('.') && !p.endsWith('.lock')),
      '请输入有效的分支名',
    ),
};
export const splitValues = (value: string) => [...new Set(value.split(/[,，\s]+/).filter(Boolean))];

// Tags accept Unicode and release metadata that portable branch names do not.
export const tagName = z
  .string()
  .trim()
  .min(1)
  .refine(
    (name) =>
      !name.startsWith('-') &&
      !name.endsWith('.') &&
      !name.includes('..') &&
      !name.includes('@{') &&
      !/[\s~^:?*[\\]/u.test(name) &&
      name.split('/').every((p) => p && !p.startsWith('.') && !p.endsWith('.lock')) &&
      new TextEncoder().encode(`refs/tags/${name}`).length <= 1024,
  );
