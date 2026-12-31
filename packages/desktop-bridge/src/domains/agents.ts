import { z } from 'zod';

/** Built-in external coding agent identifiers supported by pluggable adapters. */
export const AgentAdapterIdSchema = z.enum(['codex', 'claude_code', 'gemini', 'cursor']);

/** Detection status for one local external coding agent installation. */
export const DetectedAgentSchema = z.object({
  id: AgentAdapterIdSchema,
  label: z.string().min(1),
  installed: z.boolean(),
  configPath: z.string().min(1),
  mcpConfigured: z.boolean(),
  configuredEndpoint: z.string().nullable(),
  /** Reserved for the upcoming official SoloMast skill installer. */
  skillInstalled: z.boolean(),
  skillVersion: z.string().nullable(),
  notes: z.string(),
});

/** Input for previewing or applying SoloMast MCP configuration to an external agent. */
export const AgentMcpConfigureInputSchema = z.object({
  adapterId: AgentAdapterIdSchema,
  endpoint: z
    .string()
    .trim()
    .url()
    .refine((value) => value.startsWith('https://') || value.startsWith('http://'), {
      message: 'MCP endpoint must use http:// or https://.',
    }),
  token: z.string().min(8).max(512).optional(),
  useEnvVar: z.boolean().default(false),
});

/** Diff preview returned before mutating any local external agent config file. */
export const AgentMcpPlanSchema = z.object({
  adapterId: AgentAdapterIdSchema,
  configPath: z.string().min(1),
  existed: z.boolean(),
  changed: z.boolean(),
  previewBefore: z.string(),
  previewAfter: z.string(),
  summary: z.string(),
});

/** Result after safely writing an agent config with an automatic backup copy. */
export const AgentMcpApplyResultSchema = z.object({
  adapterId: AgentAdapterIdSchema,
  configPath: z.string().min(1),
  backupPath: z.string().nullable(),
  applied: z.boolean(),
  summary: z.string(),
});

/** Summary of the canonical SoloMast bootstrap skill and its symlinks across agents. */
export const SkillSyncStatusSchema = z.object({
  version: z.string().min(1),
  canonicalDir: z.string().min(1),
  linkedTargets: z.array(
    z.object({
      id: z.string().min(1),
      label: z.string().min(1),
      installed: z.boolean(),
      linked: z.boolean(),
      linkPath: z.string().min(1),
    }),
  ),
  bootstrapMarkdown: z.string().min(1),
});

/** Input for unlinking the SoloMast skill from a specific agent directory. */
export const RemoveSkillInputSchema = z.object({
  targetId: z.enum(['codex', 'claude_code', 'gemini', 'antigravity', 'cursor']),
});

export type AgentAdapterId = z.infer<typeof AgentAdapterIdSchema>;
export type DetectedAgent = z.infer<typeof DetectedAgentSchema>;
export type AgentMcpConfigureInput = z.infer<typeof AgentMcpConfigureInputSchema>;
export type AgentMcpPlan = z.infer<typeof AgentMcpPlanSchema>;
export type AgentMcpApplyResult = z.infer<typeof AgentMcpApplyResultSchema>;
export type SkillSyncStatus = z.infer<typeof SkillSyncStatusSchema>;
export type RemoveSkillInput = z.infer<typeof RemoveSkillInputSchema>;
