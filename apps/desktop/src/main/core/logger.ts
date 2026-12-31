import { appendFile, mkdir, readFile } from 'node:fs/promises';
import { join } from 'node:path';

const REDACT_PATTERNS = [
  /sm_agt_[A-Za-z0-9_-]+/g,
  /Bearer\s+[A-Za-z0-9._~+/-]+=*/gi,
  /("?(?:token|password|secret|cookie|authorization)"?\s*[:=]\s*"?)([^",\s}]+)/gi,
];

/** Redacts tokens, cookies, and secret fields before writing logs or diagnostic bundles. */
export function redactLogText(input: string): string {
  let out = input;
  for (const pattern of REDACT_PATTERNS) {
    out = out.replace(pattern, (match, prefix?: string) =>
      typeof prefix === 'string' && prefix.length > 0 && match.startsWith(prefix)
        ? `${prefix}[REDACTED]`
        : '[REDACTED]',
    );
  }
  return out;
}

/** Structured, redacted ring-buffered file logger for desktop main process diagnostics. */
export class DesktopLogger {
  private readonly logFilePath: string;

  constructor(private readonly configDir: string) {
    this.logFilePath = join(configDir, 'logs', 'desktop.log');
  }

  info(scope: string, message: string, meta?: Record<string, unknown>): void {
    void this.write('INFO', scope, message, meta);
  }

  warn(scope: string, message: string, meta?: Record<string, unknown>): void {
    void this.write('WARN', scope, message, meta);
  }

  error(scope: string, message: string, meta?: Record<string, unknown>): void {
    void this.write('ERROR', scope, message, meta);
  }

  async readRecentLogs(maxBytes = 65536): Promise<string> {
    try {
      const content = await readFile(this.logFilePath, 'utf8');
      if (content.length <= maxBytes) {
        return content;
      }
      return content.slice(content.length - maxBytes);
    } catch {
      return '';
    }
  }

  private async write(
    level: 'INFO' | 'WARN' | 'ERROR',
    scope: string,
    message: string,
    meta?: Record<string, unknown>,
  ): Promise<void> {
    try {
      await mkdir(join(this.configDir, 'logs'), { recursive: true, mode: 0o700 });
      const entry = JSON.stringify({
        ts: new Date().toISOString(),
        level,
        scope,
        message: redactLogText(message),
        meta: meta ? JSON.parse(redactLogText(JSON.stringify(meta))) : undefined,
      });
      await appendFile(this.logFilePath, `${entry}\n`, { encoding: 'utf8', mode: 0o600 });
    } catch {
      // Avoid crashing the desktop shell if disk logging fails.
    }
  }
}
