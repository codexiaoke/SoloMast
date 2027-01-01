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
  allowTun: z.boolean().optional(),
  stun: z.string().min(1).max(190).optional(),
  state: z.enum(['disconnected', 'expired', 'starting', 'listening', 'tun']),
  path: z
    .object({
      state: z.enum(['direct', 'relay', 'unreachable', 'unknown']),
      hops: z.number().int().min(1).max(255).optional(),
      relay: z
        .string()
        .regex(/^[a-zA-Z0-9-]{1,29}$/)
        .optional(),
      nextHopMs: z.number().positive().optional(),
      quality: z
        .object({
          reason: z.enum(['single', 'sampling', 'steady', 'confirming', 'cooldown', 'switched']),
          switches: z.number().int().nonnegative().max(4294967295),
          onward: z.boolean(),
        })
        .strict()
        .optional(),
      sampledAt: z.string().datetime(),
      changedAt: z.string().datetime(),
    })
    .optional(),
});

/** Preflight accepts no paths, routes, credentials or lease options. */
export const CheckTunnelInputSchema = z
  .object({
    instanceId: z.string().uuid(),
    p2p: z.boolean().optional(),
  })
  .strict();

/** Only normalized local check results can reach the renderer. */
export const TunnelStatusSchema = z.enum([
  'ready',
  'disabled',
  'invalidGrant',
  'expired',
  'notApproved',
  'noStun',
  'busy',
  'routeConflict',
  'routesUnavailable',
  'coreMissing',
  'tunMissing',
  'permissionDenied',
  'helperOffline',
  'helperRejected',
  'localApprovalMissing',
  'unsupported',
]);

/** The daemon resolves the approved destination for an existing instance. */
export const ConnectNetworkInputSchema = z
  .object({
    instanceId: z.string().uuid(),
    p2p: z.boolean().optional(),
    observe: z.boolean().optional(),
    tun: z.boolean().optional(),
  })
  .strict()
  .refine((input) => !(input.observe && input.tun));

/** The request digest is safe to relay to the approving owner. */
export const NetworkRequestCodeSchema = z.object({
  code: z.string().regex(/^[a-f0-9]{64}$/),
  expiresAt: z.string().datetime(),
});

/** The destination, credential and panel URL are exclusively resolved by the device. */
export const NetworkInvitationInputSchema = z
  .object({
    invitation: z
      .string()
      .regex(/^wks_[0-7][0-9a-hjkmnp-tv-z]{25}\.vnm_[0-7][0-9a-hjkmnp-tv-z]{25}$/),
    port: z.number().int().min(1024).max(65535),
  })
  .strict();

/** Renderer-safe projection used at review and after private installation. */
export const NetworkOfferSchema = z.object({
  label: z.string().min(1).max(100),
  instanceId: z.string().uuid(),
  virtualAddress: z.string().min(1),
  localTarget: z.string().regex(/^127\.0\.0\.1:\d+$/),
  destination: z.string().min(1),
  expiresAt: z.string().datetime(),
  allowTun: z.boolean().optional(),
  stun: z.string().min(1).max(190).optional(),
  confirmed: z.boolean(),
  relayCount: z.number().int().min(0).max(15).optional(),
});

export type NetworkRequestCode = z.infer<typeof NetworkRequestCodeSchema>;
export type NetworkInvitationInput = z.infer<typeof NetworkInvitationInputSchema>;
export type NetworkOffer = z.infer<typeof NetworkOfferSchema>;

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

/** Identifies an existing virtual network for a read-only check. */
export type CheckTunnelInput = z.infer<typeof CheckTunnelInputSchema>;
/** Local preflight result without any host diagnostics. */
export type TunnelStatus = z.infer<typeof TunnelStatusSchema>;
export type ConnectNetworkInput = z.infer<typeof ConnectNetworkInputSchema>;
export type LocalNetwork = z.infer<typeof LocalNetworkSchema>;
export type HostRole = z.infer<typeof HostRoleSchema>;
export type ActiveLocalShare = z.infer<typeof ActiveLocalShareSchema>;
export type DaemonStatus = z.infer<typeof DaemonStatusSchema>;
export type SetHostRoleInput = z.infer<typeof SetHostRoleInputSchema>;
export type SetRemotePausedInput = z.infer<typeof SetRemotePausedInputSchema>;
export type CreateLocalPreviewInput = z.infer<typeof CreateLocalPreviewInputSchema>;
export type StopLocalShareInput = z.infer<typeof StopLocalShareInputSchema>;
