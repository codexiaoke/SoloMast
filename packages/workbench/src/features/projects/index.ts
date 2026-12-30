/** Shares the complete workspace project list with credential settings. */
export { useProjectsList } from './api/use-project-detail';
/** Public entry exports for the projects domain feature. */
export { ImportProjectsPage } from './pages/import-projects';
export { ProjectDetailPage, type ProjectDetailPageProps } from './pages/project-detail';
/** Agent-managed iterations and project milestones without the project editor. */
export { IterationsSection as ProjectPlanPage } from './pages/project-detail/sections/iterations-section';
export type { ProjectDetailTab } from './pages/project-detail/use-project-detail-page';
/** Read-only project documentation, review and revision history. */
export { ProjectDocumentsPage } from './pages/project-documents';
/** Read-only service inventory and deployment reports from project agents. */
export { ProjectEnvironmentsPage } from './pages/project-environments';
export { ProjectListPage } from './pages/project-list';
export { ReposCenterPage } from './pages/repos-center';
