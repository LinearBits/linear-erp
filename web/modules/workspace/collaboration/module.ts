import {
  BellIcon,
  FolderKanbanIcon,
  KanbanSquareIcon,
  LayoutDashboardIcon,
  LayoutTemplateIcon,
  SlidersHorizontalIcon,
  UsersIcon,
} from 'lucide-react';
import { defineEntitySurface } from '@erp/kit/entity';
import { TASK_CATEGORY_OPTIONS } from '@erp/kit/formDefaults';
import { defineModule } from '@linearbits/sdk';
import { projectsSurface } from './lib/projects';
import { PRIORITY_OPTIONS, tasksSurface } from './lib/tasks';

const taskTemplatesSurface = defineEntitySurface({
  id: 'task-templates',
  entity: 'TaskTemplate',
  title: 'Task templates',
  noun: 'Task template',
  description: 'Reusable checklists and task blueprints for recurring team workflows.',
  resource: 'tasks',
  backendModules: ['collaboration'],
  titleField: 'name',
  defaultSort: 'name',
  searchFields: ['name', 'category', 'title_template'],
  lockedWhen: { is_system: true },
  allowCreate: true,
  allowEdit: true,
  allowDelete: true,
  fields: [
    { key: 'name', label: 'Template', type: 'text', required: true, column: true },
    {
      key: 'category',
      label: 'Category',
      type: 'text',
      column: true,
      defaultValue: 'general',
      suggestions: TASK_CATEGORY_OPTIONS,
    },
    { key: 'title_template', label: 'Default title', type: 'text', column: true },
    {
      key: 'default_priority',
      label: 'Priority',
      type: 'enum',
      column: true,
      defaultValue: 'medium',
      options: PRIORITY_OPTIONS,
      hint: 'Tasks made from this template start at this priority.',
    },
    {
      key: 'estimated_hours',
      label: 'Est. hours',
      type: 'number',
      column: true,
      hint: 'How long one task from this template usually takes.',
    },
    { key: 'usage_count', label: 'Uses', type: 'integer', column: true, readOnly: true },
    { key: 'is_active', label: 'Active', type: 'boolean', column: true, defaultValue: true },
    { key: 'description_template', label: 'Body template', type: 'longtext', column: false },
    { key: 'is_system', label: 'Built in', type: 'boolean', column: false, readOnly: true },
  ],
});

/**
 * Collaboration (linear-erp `domains/collaboration`): Team hub, the work
 * board by stage or by person, tasks, projects (each with its own page of
 * tasks and progress), templates that make a task or a whole project, the
 * notifications inbox grouped by day, record or kind, and preferences.
 */
export default defineModule({
  id: 'collaboration',
  suite: 'crm-ops',
  title: 'Collaboration',
  description: 'Tasks and projects the team works through, and the notifications sent to you.',
  icon: UsersIcon,
  category: 'Workspace',
  order: 10,
  backendModules: [],
  entities: [tasksSurface, projectsSurface, taskTemplatesSurface],
  pages: [
    {
      path: '',
      title: 'Overview',
      icon: LayoutDashboardIcon,
      load: () => import('./pages/CollaborationHubPage'),
    },
    {
      path: 'board',
      title: 'Work board',
      icon: KanbanSquareIcon,
      permission: 'tasks:view',
      backendModules: ['collaboration'],
      load: () => import('./pages/WorkBoardPage'),
    },
    {
      path: 'templates',
      title: 'Templates',
      icon: LayoutTemplateIcon,
      permission: 'tasks:create',
      backendModules: ['collaboration'],
      load: () => import('./pages/WorkTemplatesPage'),
    },
    {
      path: 'project',
      title: 'Project',
      icon: FolderKanbanIcon,
      permission: 'projects:view',
      nav: false,
      backendModules: ['timesheets'],
      load: () => import('./pages/ProjectDetailPage'),
    },
    {
      path: 'notifications',
      title: 'Notifications',
      icon: BellIcon,
      permission: 'notifications:view',
      load: () => import('./pages/NotificationsHubPage'),
    },
    {
      path: 'notification-preferences',
      title: 'Notification preferences',
      nav: false,
      icon: SlidersHorizontalIcon,
      load: () => import('./pages/NotificationPreferencesPage'),
    },
  ],
});
