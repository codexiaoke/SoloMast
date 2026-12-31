import './repos.css';

/** Provides only the metadata needed by the shell and command palette. */
export { useReposSidebarSummary } from './api/workspace';
/** Shared validated URL state for console and anonymous repository links. */
export { overviewSearch, repoSearch } from './navigation';
/** Anonymous portal mounted outside workspace authentication. */
export { PublicRepoShell } from './pages/public-repo';
/** Branch and tag management. */
export { RepoBranchesPage } from './pages/repo-branches';
/** Workspace file browser and guarded editor. */
export { RepoCodePage } from './pages/repo-code';
/** Workspace history, revisions and comparisons. */
export { RepoCommitsPage } from './pages/repo-commits';
/** Fork network and guarded upstream synchronization. */
export { RepoForksPage } from './pages/repo-forks';
/** Repository navigation for collaboration and administration. */
export { RepoModulePage } from './pages/repo-module';
/** Repository pull request inbox and review workspace. */
export { RepoPullsPage } from './pages/repo-pulls';
/** Repository access, protections and lifecycle controls. */
export { RepoSettingsPage } from './pages/repo-settings';
/** Current member's import queue. */
export { ReposImportsPage } from './pages/repos-imports';
/** Workspace repository catalog and health dashboard. */
export { ReposOverviewPage } from './pages/repos-overview';
/** Pull requests across visible repositories. */
export { ReposPullsPage } from './pages/repos-pulls';
