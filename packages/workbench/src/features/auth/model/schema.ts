import { z } from 'zod';

/** Step 1 credential schema enforcing non-empty operator identity and minimum passphrase length. */
export const credentialsSchema = z.object({
  account: z.string().trim().min(3, '请输入有效的管理员账号或邮箱'),
  password: z.string().min(8, '主口令长度至少为 8 位'),
});

/** Step 2 six-digit TOTP authenticator verification schema. */
export const totpSchema = z.object({
  code: z.string().regex(/^\d{6}$/, '请输入验证器中的 6 位数字动态码'),
});

/** Step 2 one-time recovery code schema when authenticator device is unavailable. */
export const recoverySchema = z.object({
  recoveryCode: z
    .string()
    .trim()
    .regex(/^[A-Za-z0-9]{4}-[A-Za-z0-9]{4}-[A-Za-z0-9]{4}$/, '请输入形如 XXXX-XXXX-XXXX 的恢复码'),
});
