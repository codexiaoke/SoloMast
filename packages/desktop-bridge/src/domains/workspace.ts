import { z } from 'zod';

/** Output returned when the user selects or cancels a local project directory. */
export const PickDirectoryResultSchema = z.object({
  canceled: z.boolean(),
  directoryPath: z.string().min(1).nullable(),
});

/** Read-only summary of a local project discovered inside a user-consented folder. */
export const DiscoveredLocalProjectSchema = z.object({
  name: z.string().min(1),
  directoryPath: z.string().min(1),
  gitRemoteUrl: z.string().nullable(),
  gitBranch: z.string().nullable(),
  readmeExcerpt: z.string().nullable(),
  stackHints: z.array(z.string()),
});

/** Result of picking and scanning a parent directory for local Git/code projects. */
export const ScanWorkspaceResultSchema = z.object({
  canceled: z.boolean(),
  rootPath: z.string().nullable(),
  projects: z.array(DiscoveredLocalProjectSchema),
});

/** Persisted mapping between a local folder and a SoloMast project ID. */
export const ProjectDirectoryBindingSchema = z.object({
  projectId: z.string().min(1).max(128),
  projectName: z.string().min(1).max(200),
  directoryPath: z.string().min(1).max(1024),
  updatedAt: z.string(),
});

/** Input for saving a local folder binding for a SoloMast project. */
export const BindProjectDirectoryInputSchema = z.object({
  projectId: z.string().min(1).max(128),
  projectName: z.string().trim().min(1).max(200),
  directoryPath: z.string().min(1).max(1024),
});

/** Input for removing a local folder binding. */
export const UnbindProjectDirectoryInputSchema = z.object({
  projectId: z.string().min(1).max(128),
});

/** Input for cloning a hosted Git repository into a user-selected directory. */
export const CloneRepositoryInputSchema = z.object({
  cloneUrl: z
    .string()
    .trim()
    .min(1)
    .max(1024)
    .refine(
      (value) =>
        value.startsWith('https://') ||
        value.startsWith('http://') ||
        value.startsWith('ssh://') ||
        /^git@[a-zA-Z0-9._-]+:/.test(value),
      { message: 'Clone URL must use http(s)://, ssh://, or git@host:path format.' },
    ),
  repoName: z
    .string()
    .trim()
    .min(1)
    .max(120)
    .refine((value) => !value.includes('/') && !value.includes('\\') && !value.includes('..'), {
      message: 'Repository name cannot contain path separators.',
    }),
  projectId: z.string().min(1).max(128).optional(),
  projectName: z.string().trim().min(1).max(200).optional(),
});

/** Result after cloning a repository locally. */
export const CloneRepositoryResultSchema = z.object({
  canceled: z.boolean(),
  directoryPath: z.string().nullable(),
  boundProjectId: z.string().nullable(),
});

/** Read-only summary of a local ~/.ssh/*.pub key available for import. */
export const LocalSshKeySchema = z.object({
  name: z.string().min(1),
  algorithm: z.string().min(1),
  comment: z.string(),
  publicKey: z.string().min(1),
});

/** Detected local tool able to open a bound project directory. */
export const LocalOpenerSchema = z.object({
  id: z.enum(['file_manager', 'terminal', 'vscode', 'cursor', 'zed']),
  label: z.string().min(1),
  available: z.boolean(),
});

/** Input for opening an already-bound SoloMast project in an allowlisted local tool. */
export const OpenProjectInToolInputSchema = z.object({
  projectId: z.string().min(1).max(128),
  openerId: LocalOpenerSchema.shape.id,
});

export type PickDirectoryResult = z.infer<typeof PickDirectoryResultSchema>;
export type DiscoveredLocalProject = z.infer<typeof DiscoveredLocalProjectSchema>;
export type ScanWorkspaceResult = z.infer<typeof ScanWorkspaceResultSchema>;
export type ProjectDirectoryBinding = z.infer<typeof ProjectDirectoryBindingSchema>;
export type BindProjectDirectoryInput = z.infer<typeof BindProjectDirectoryInputSchema>;
export type UnbindProjectDirectoryInput = z.infer<typeof UnbindProjectDirectoryInputSchema>;
export type CloneRepositoryInput = z.infer<typeof CloneRepositoryInputSchema>;
export type CloneRepositoryResult = z.infer<typeof CloneRepositoryResultSchema>;
export type LocalSshKey = z.infer<typeof LocalSshKeySchema>;
export type LocalOpener = z.infer<typeof LocalOpenerSchema>;
export type OpenProjectInToolInput = z.infer<typeof OpenProjectInToolInputSchema>;
