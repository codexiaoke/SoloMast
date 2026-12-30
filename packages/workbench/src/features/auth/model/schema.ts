import { z } from 'zod';

const USERNAME_PATTERN = /^[a-zA-Z0-9._-]{3,64}$/;

/** Legacy/shared credential schema kept compatible with existing auth validation tests. */
export const credentialsSchema = z.object({
  account: z.string().trim().min(3, '请输入有效的管理员账号或邮箱'),
  password: z.string().min(8, '主口令长度至少为 8 位'),
});

/** Login form validation matching panel POST /api/v1/auth/login. */
export const loginSchema = z.object({
  username: z
    .string()
    .trim()
    .regex(USERNAME_PATTERN, '用户名需为 3–64 位字母、数字、点、下划线或连字符'),
  password: z.string().min(1, '请输入主口令'),
});

/** Initial administrator bootstrap validation matching panel POST /api/v1/auth/bootstrap. */
export const bootstrapSchema = z.object({
  username: z
    .string()
    .trim()
    .regex(USERNAME_PATTERN, '用户名需为 3–64 位字母、数字、点、下划线或连字符'),
  password: z.string().min(12, '初始化主口令长度需在 12–128 位之间').max(128),
  displayName: z.string().trim().max(80, '显示名称最多 80 字符').optional(),
  workspaceName: z.string().trim().max(80, '空间名称最多 80 字符').optional(),
});

/** Step 2 six-digit TOTP authenticator verification schema (reserved for future TOTP UI wiring). */
export const totpSchema = z.object({
  code: z.string().regex(/^\d{6}$/, '请输入验证器中的 6 位数字动态码'),
});

/** Step 2 one-time recovery code schema (reserved for future TOTP UI wiring). */
export const recoverySchema = z.object({
  recoveryCode: z
    .string()
    .trim()
    .regex(/^[A-Za-z0-9]{4}-[A-Za-z0-9]{4}-[A-Za-z0-9]{4}$/, '请输入形如 XXXX-XXXX-XXXX 的恢复码'),
});
