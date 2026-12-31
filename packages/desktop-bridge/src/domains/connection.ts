import { z } from 'zod';

/** Empty input schema for parameterless desktop IPC calls. */
export const EmptyInputSchema = z.undefined().optional();

/** Validated http(s) SoloMast panel origin URL. */
export const PanelUrlSchema = z
  .string()
  .trim()
  .min(1)
  .max(512)
  .url()
  .refine((value) => value.startsWith('https://') || value.startsWith('http://'), {
    message: 'Panel URL must use http:// or https://.',
  });

/** SHA-256 certificate fingerprint presented during TOFU self-signed confirmation. */
export const TofuCertificateInfoSchema = z.object({
  host: z.string().min(1),
  subject: z.string(),
  issuer: z.string(),
  validFrom: z.string(),
  validTo: z.string(),
  fingerprint256: z.string().min(1),
});

/** Input for probing a candidate panel URL before persisting it. */
export const ProbePanelInputSchema = z.object({
  panelUrl: PanelUrlSchema,
  trustedFingerprint256: z.string().min(1).max(128).optional(),
});

/** Result returned when probing a self-hosted SoloMast panel endpoint. */
export const ProbePanelResultSchema = z.object({
  status: z.enum(['ok', 'untrusted_certificate', 'unreachable', 'incompatible']),
  normalizedUrl: z.string(),
  panelVersion: z.string().nullable(),
  message: z.string(),
  certificate: TofuCertificateInfoSchema.nullable(),
});

/** Input for persisting the single primary panel connection and optional TOFU trust. */
export const SavePanelConnectionInputSchema = z.object({
  panelUrl: PanelUrlSchema,
  trustedFingerprint256: z.string().min(1).max(128).optional(),
});

/** Active connection state exposed to the renderer shell. */
export const PanelConnectionStateSchema = z.object({
  configured: z.boolean(),
  panelUrl: z.string().nullable(),
  proxyBaseUrl: z.string().nullable(),
  trustedFingerprint256: z.string().nullable(),
  panelVersion: z.string().nullable(),
  lastConnectedAt: z.string().nullable(),
});

export type TofuCertificateInfo = z.infer<typeof TofuCertificateInfoSchema>;
export type ProbePanelInput = z.infer<typeof ProbePanelInputSchema>;
export type ProbePanelResult = z.infer<typeof ProbePanelResultSchema>;
export type SavePanelConnectionInput = z.infer<typeof SavePanelConnectionInputSchema>;
export type PanelConnectionState = z.infer<typeof PanelConnectionStateSchema>;
