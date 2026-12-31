import { z } from 'zod';

/** Static and runtime metadata about the Electron desktop shell. */
export const DesktopAppInfoSchema = z.object({
  version: z.string().min(1),
  platform: z.enum(['darwin', 'linux', 'win32']),
  arch: z.string().min(1),
  configDir: z.string().min(1),
  systemProxyDetected: z.boolean(),
});

/** Input for opening an allowlisted http(s) external URL in the OS browser. */
export const OpenExternalUrlInputSchema = z.object({
  url: z
    .string()
    .url()
    .refine((value) => value.startsWith('https://') || value.startsWith('http://'), {
      message: 'Only http(s) URLs may be opened externally.',
    }),
});

/** Input for copying a vault secret to clipboard with reliable background auto-clear. */
export const CopySecretInputSchema = z.object({
  value: z.string().min(1).max(16384),
  clearAfterMs: z.number().int().min(5000).max(300000).default(30000),
});

/** Input for triggering a native OS notification with an optional deep-link route. */
export const ShowNotificationInputSchema = z.object({
  title: z.string().trim().min(1).max(120),
  body: z.string().trim().min(1).max(400),
  route: z
    .string()
    .trim()
    .max(256)
    .refine((value) => value.startsWith('/'), {
      message: 'Notification route must be an internal path starting with /.',
    })
    .optional(),
});

/** Installation status of the bundled solomast CLI in the user's PATH. */
export const CliStatusSchema = z.object({
  bundledAvailable: z.boolean(),
  bundledPath: z.string().nullable(),
  installedInPath: z.boolean(),
  installPath: z.string().nullable(),
  version: z.string().nullable(),
});

/** Result of checking desktop shell and bundled Go binary update status. */
export const UpdateCheckResultSchema = z.object({
  currentVersion: z.string().min(1),
  latestVersion: z.string().nullable(),
  updateAvailable: z.boolean(),
  releaseUrl: z.string().nullable(),
  notes: z.string(),
});

/** Result of exporting redacted desktop diagnostics to a user-selected file. */
export const DiagnosticsExportResultSchema = z.object({
  canceled: z.boolean(),
  filePath: z.string().nullable(),
});

export type DesktopAppInfo = z.infer<typeof DesktopAppInfoSchema>;
export type OpenExternalUrlInput = z.infer<typeof OpenExternalUrlInputSchema>;
export type CopySecretInput = z.infer<typeof CopySecretInputSchema>;
export type ShowNotificationInput = z.infer<typeof ShowNotificationInputSchema>;
export type CliStatus = z.infer<typeof CliStatusSchema>;
export type UpdateCheckResult = z.infer<typeof UpdateCheckResultSchema>;
export type DiagnosticsExportResult = z.infer<typeof DiagnosticsExportResultSchema>;
