import { describe, expect, it } from 'vitest';

import { OpenExternalUrlInputSchema } from './schemas';

describe('desktop-bridge schemas', () => {
  it('accepts https URLs and rejects javascript/file protocols', () => {
    expect(OpenExternalUrlInputSchema.safeParse({ url: 'https://example.com' }).success).toBe(true);
    expect(OpenExternalUrlInputSchema.safeParse({ url: 'file:///etc/passwd' }).success).toBe(false);
    expect(OpenExternalUrlInputSchema.safeParse({ url: 'javascript:alert(1)' }).success).toBe(
      false,
    );
  });
});
