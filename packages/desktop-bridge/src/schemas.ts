import { z } from 'zod';

/** Empty input schema for parameterless desktop IPC calls. */
export const EmptyInputSchema = z.undefined().optional();

/** Output returned when the user selects or cancels a local project directory. */
export const PickDirectoryResultSchema = z.object({
  canceled: z.boolean(),
  directoryPath: z.string().min(1).nullable(),
});

/** Summary of the independent Go device daemon observed over local IPC. */
export const DaemonStatusSchema = z.object({
  connected: z.boolean(),
  hostingMode: z.enum(['full', 'restricted', 'unpaired']),
  privilegeMode: z.enum(['none', 'on_demand', 'persistent']),
  activeShares: z.number().int().nonnegative(),
});

/** Input for stopping a single local database tunnel or frpc share. */
export const StopLocalShareInputSchema = z.object({
  shareId: z.string().min(1).max(128),
});

/** Static metadata about the running Electron desktop shell. */
export const DesktopAppInfoSchema = z.object({
  version: z.string().min(1),
  platform: z.enum(['darwin', 'linux', 'win32']),
});

/** Input for opening an allowlisted https:// external URL in the OS browser. */
export const OpenExternalUrlInputSchema = z.object({
  url: z
    .string()
    .url()
    .refine((value) => value.startsWith('https://') || value.startsWith('http://'), {
      message: 'Only http(s) URLs may be opened externally.',
    }),
});

export type PickDirectoryResult = z.infer<typeof PickDirectoryResultSchema>;
export type DaemonStatus = z.infer<typeof DaemonStatusSchema>;
export type StopLocalShareInput = z.infer<typeof StopLocalShareInputSchema>;
export type DesktopAppInfo = z.infer<typeof DesktopAppInfoSchema>;
export type OpenExternalUrlInput = z.infer<typeof OpenExternalUrlInputSchema>;
