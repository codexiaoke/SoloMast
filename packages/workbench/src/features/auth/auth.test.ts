import { describe, expect, it } from 'vitest';

import {
  bootstrapSchema,
  credentialsSchema,
  loginSchema,
  recoverySchema,
  totpSchema,
} from './model/schema';

describe('auth Zod validation schemas', () => {
  it('validates administrator credentials and rejects short passphrases', () => {
    expect(
      credentialsSchema.safeParse({ account: 'xiaoke@solomast.local', password: 'strong-password' })
        .success,
    ).toBe(true);
    expect(credentialsSchema.safeParse({ account: 'xk', password: '123' }).success).toBe(false);
  });

  it('enforces backend bootstrap and password login rules', () => {
    expect(loginSchema.safeParse({ username: 'xiaoke', password: 'any-password' }).success).toBe(
      true,
    );
    expect(loginSchema.safeParse({ username: 'a b', password: 'ok' }).success).toBe(false);
    expect(bootstrapSchema.safeParse({ username: 'xiaoke', password: 'too-short' }).success).toBe(
      false,
    );
    expect(
      bootstrapSchema.safeParse({
        username: 'xiaoke',
        password: 'strong-admin-password-2026!',
        workspaceName: '个人工作台',
      }).success,
    ).toBe(true);
  });

  it('enforces exact 6-digit TOTP codes and dashed recovery codes', () => {
    expect(totpSchema.safeParse({ code: '482910' }).success).toBe(true);
    expect(totpSchema.safeParse({ code: '48291' }).success).toBe(false);
    expect(recoverySchema.safeParse({ recoveryCode: 'SM7K-92PX-4Q8A' }).success).toBe(true);
    expect(recoverySchema.safeParse({ recoveryCode: 'invalid' }).success).toBe(false);
  });
});
