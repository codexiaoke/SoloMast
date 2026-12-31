import { z } from 'zod';

/** Three-tier host identity selectable after connecting to the primary panel. */
export const HostRoleSchema = z.enum(['client_only', 'dev_channel', 'edge_node']);

/** Active local share managed by the independent Go solomast-device daemon. */
export const ActiveLocalShareSchema = z.object({
  id: z.string().min(1).max(128),
  kind: z.enum(['preview', 'db_tunnel', 'frp_service', 'mesh']),
  label: z.string().min(1),
  localTarget: z.string().min(1),
  virtualAddress: z.string().optional(),
  destination: z.string().optional(),
  publicUrl: z.string().nullable(),
  verifiedAt: z.string().datetime().optional(),
  expiresAt: z.string().nullable(),
  createdBy: z.enum(['desktop', 'cli', 'mcp', 'panel']),
});

/** Restricted per-device view. Keys and peer configuration must never enter the renderer. */
export const LocalNetworkSchema = ActiveLocalShareSchema.extend({
  id: z.string().uuid(),
  kind: z.literal('mesh'),
  publicUrl: z.null(),
  virtualAddress: z.string().min(1),
  destination: z.string().min(1),
  expiresAt: z.string().datetime(),
  state: z.enum(['disconnected', 'expired', 'starting', 'listening']),
});

/** The daemon resolves the approved destination for an existing instance. */
export const ConnectNetworkInputSchema = z.object({ instanceId: z.string().uuid() }).strict();

/** Summary of the independent Go device background service over local IPC. */
export const DaemonStatusSchema = z.object({
  connected: z.boolean(),
  installed: z.boolean(),
  hostRole: HostRoleSchema,
  hostingMode: z.enum(['full', 'restricted', 'unpaired']),
  privilegeMode: z.enum(['none', 'on_demand', 'persistent']),
  remotePaused: z.boolean(),
  daemonVersion: z.string().nullable(),
  activeShares: z.number().int().nonnegative(),
  shares: z.array(ActiveLocalShareSchema),
});

/** Input for switching the local machine role (client-only, dev channel, or edge node). */
export const SetHostRoleInputSchema = z.object({
  role: HostRoleSchema,
  hostingMode: z.enum(['restricted', 'full']).optional(),
  pairingToken: z.string().max(512).optional(),
});

/** Input for toggling local remote-management pause even when the panel is offline. */
export const SetRemotePausedInputSchema = z.object({
  paused: z.boolean(),
});

/** Input for exposing a local loopback development port as a time-limited preview. */
export const CreateLocalPreviewInputSchema = z
  .object({
    port: z.number().int().min(1).max(65535),
    label: z.string().trim().min(1).max(80).optional(),
    publish: z.boolean().optional(),
    ttlMinutes: z.number().int().min(1).max(10080).optional(),
  })
  .strict()
  .transform((input) => ({
    ...input,
    ttlMinutes: input.ttlMinutes ?? (input.publish ? 1440 : 120),
  }));

/** Input for stopping a single active local tunnel or preview share. */
export const StopLocalShareInputSchema = z.object({
  shareId: z.string().min(1).max(128),
});

export type ConnectNetworkInput = z.infer<typeof ConnectNetworkInputSchema>;
export type LocalNetwork = z.infer<typeof LocalNetworkSchema>;
export type HostRole = z.infer<typeof HostRoleSchema>;
export type ActiveLocalShare = z.infer<typeof ActiveLocalShareSchema>;
export type DaemonStatus = z.infer<typeof DaemonStatusSchema>;
export type SetHostRoleInput = z.infer<typeof SetHostRoleInputSchema>;
export type SetRemotePausedInput = z.infer<typeof SetRemotePausedInputSchema>;
export type CreateLocalPreviewInput = z.infer<typeof CreateLocalPreviewInputSchema>;
export type StopLocalShareInput = z.infer<typeof StopLocalShareInputSchema>;
