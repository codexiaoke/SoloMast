import {
  BindProjectDirectoryInputSchema,
  CloneRepositoryInputSchema,
  DESKTOP_CHANNELS,
  EmptyInputSchema,
  OpenProjectInToolInputSchema,
  UnbindProjectDirectoryInputSchema,
} from '@solomast/desktop-bridge';
import { dialog } from 'electron';

import type { WindowManager } from '../../app/window-manager';
import type { ProjectBindingManager } from '../../modules/workspace/bindings';
import { cloneRepositoryInto, listLocalSshPublicKeys } from '../../modules/workspace/git-ops';
import type { WorkspaceOpenerService } from '../../modules/workspace/openers';
import { scanConsentedDirectory } from '../../modules/workspace/scanner';
import { registerVerifiedIpc } from '../registry';

export interface WorkspaceHandlerDeps {
  windows: WindowManager;
  bindings: ProjectBindingManager;
  openers: WorkspaceOpenerService;
}

/** Registers IPC handlers for user-consented project directories, bindings, Git clone, SSH keys, and openers. */
export function registerWorkspaceHandlers({
  windows,
  bindings,
  openers,
}: WorkspaceHandlerDeps): void {
  const showDirectoryPicker = async (title: string): Promise<string | null> => {
    const parent = windows.getWindow();
    const options = { properties: ['openDirectory' as const], title };
    const result = parent
      ? await dialog.showOpenDialog(parent, options)
      : await dialog.showOpenDialog(options);
    return result.canceled ? null : (result.filePaths[0] ?? null);
  };

  registerVerifiedIpc(DESKTOP_CHANNELS.pickProjectDirectory, EmptyInputSchema, async () => {
    const directoryPath = await showDirectoryPicker('Select Project Folder');
    return { canceled: directoryPath === null, directoryPath };
  });

  registerVerifiedIpc(DESKTOP_CHANNELS.scanWorkspaceDirectory, EmptyInputSchema, async () => {
    const rootPath = await showDirectoryPicker('Select Workspace or Project Folder to Scan');
    if (!rootPath) {
      return { canceled: true, rootPath: null, projects: [] };
    }
    const projects = await scanConsentedDirectory(rootPath);
    return { canceled: false, rootPath, projects };
  });

  registerVerifiedIpc(DESKTOP_CHANNELS.listProjectBindings, EmptyInputSchema, async () =>
    bindings.list(),
  );

  registerVerifiedIpc(
    DESKTOP_CHANNELS.bindProjectDirectory,
    BindProjectDirectoryInputSchema,
    async (input) => bindings.bind(input),
  );

  registerVerifiedIpc(
    DESKTOP_CHANNELS.unbindProjectDirectory,
    UnbindProjectDirectoryInputSchema,
    async (input) => ({ removed: await bindings.unbind(input.projectId) }),
  );

  registerVerifiedIpc(
    DESKTOP_CHANNELS.cloneRepository,
    CloneRepositoryInputSchema,
    async (input) => {
      const parentDir = await showDirectoryPicker(`Clone ${input.repoName} Into Folder`);
      if (!parentDir) {
        return { canceled: true, directoryPath: null, boundProjectId: null };
      }
      const clonedDir = await cloneRepositoryInto(input.cloneUrl, parentDir, input.repoName);
      let boundProjectId: string | null = null;
      if (input.projectId) {
        await bindings.bind({
          projectId: input.projectId,
          projectName: input.projectName || input.repoName,
          directoryPath: clonedDir,
        });
        boundProjectId = input.projectId;
      }
      return { canceled: false, directoryPath: clonedDir, boundProjectId };
    },
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.listLocalSshKeys, EmptyInputSchema, async () =>
    listLocalSshPublicKeys(),
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.listLocalOpeners, EmptyInputSchema, async () =>
    openers.listAvailableOpeners(),
  );

  registerVerifiedIpc(
    DESKTOP_CHANNELS.openProjectInTool,
    OpenProjectInToolInputSchema,
    async (input) => ({
      opened: await openers.openBoundProject(input.projectId, input.openerId),
    }),
  );
}
