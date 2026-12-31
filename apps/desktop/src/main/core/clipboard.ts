import { createHash } from 'node:crypto';
import { clipboard } from 'electron';

/**
 * Copies sensitive vault values to the OS clipboard and reliably clears them
 * in the background after the timeout — even when the user switches apps —
 * while never erasing newer non-secret clipboard contents.
 */
export class SecureClipboard {
  private timer: ReturnType<typeof setTimeout> | null = null;
  private expectedDigest: string | null = null;

  copySecret(value: string, clearAfterMs: number): void {
    if (this.timer) {
      clearTimeout(this.timer);
      this.timer = null;
    }

    clipboard.writeText(value);
    const digest = hashText(value);
    this.expectedDigest = digest;

    this.timer = setTimeout(() => {
      this.clearIfMatching(digest);
    }, clearAfterMs);
  }

  dispose(): void {
    if (this.timer) {
      clearTimeout(this.timer);
      this.timer = null;
    }
    if (this.expectedDigest) {
      this.clearIfMatching(this.expectedDigest);
    }
  }

  private clearIfMatching(expected: string): void {
    try {
      const current = clipboard.readText();
      if (hashText(current) === expected) {
        clipboard.writeText('');
      }
    } finally {
      this.expectedDigest = null;
      this.timer = null;
    }
  }
}

function hashText(value: string): string {
  return createHash('sha256').update(value, 'utf8').digest('hex');
}
