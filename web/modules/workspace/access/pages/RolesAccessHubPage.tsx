import { lazy } from 'react';
import {
  ClipboardCheckIcon,
  Grid3x3Icon,
  LayoutTemplateIcon,
  ShieldCheckIcon,
  UserCogIcon,
} from 'lucide-react';
import { ErpTabbedPage } from '@erp/components/ErpTabbedPage';

const RolesPage = lazy(() => import('./RolesPage'));
const RoleAssignmentsPage = lazy(() => import('./RoleAssignmentsPage'));
const PermissionMatrixPage = lazy(() => import('./PermissionMatrixPage'));
const AccessReviewPage = lazy(() => import('./AccessReviewPage'));
const RoleTemplatesPage = lazy(() => import('./RoleTemplatesPage'));

/** Consolidated roles & permissions workspace replacing five separate sidebar links. */
export default function RolesAccessHubPage() {
  return (
    <ErpTabbedPage
      title="Roles & access"
      eyebrow="People and access"
      description="Roles, member assignments, permission matrix, access reviews, and templates."
      icon={ShieldCheckIcon}
      tabsLabel="Roles and access views"
      tabs={[
        {
          id: 'roles',
          label: 'Roles',
          icon: ShieldCheckIcon,
          permission: 'roles:view',
          render: () => <RolesPage />,
        },
        {
          id: 'assignments',
          label: 'Assignments',
          icon: UserCogIcon,
          permission: 'access_control:manage',
          render: () => <RoleAssignmentsPage />,
        },
        {
          id: 'matrix',
          label: 'Permission matrix',
          icon: Grid3x3Icon,
          permission: 'roles:view',
          render: () => <PermissionMatrixPage />,
        },
        {
          id: 'review',
          label: 'Access review',
          icon: ClipboardCheckIcon,
          permission: 'access_control:manage',
          render: () => <AccessReviewPage />,
        },
        {
          id: 'templates',
          label: 'Templates',
          icon: LayoutTemplateIcon,
          permission: 'roles:view',
          render: () => <RoleTemplatesPage />,
        },
      ]}
    />
  );
}
