import { useRef } from 'react';
import { useNavigate } from 'react-router-dom';
import { LayoutGridIcon, Settings2Icon } from 'lucide-react';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { ERP_PATHS } from '@erp/erpPaths';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { useErpCurrentWorkspace } from '@erp/hooks/useErpWorkspaces';
import { AppLauncherGrid } from './AppLauncher';
import { useAppSettingsPath, useLauncherApps, useLockedLauncherApps } from './launcherApps';
import { isErpOnlyHref } from './screens';

/**
 * `/erp/apps`: every app in the workspace as one grid of tiles: the ones the
 * viewer can open, then the ones they could have, with the way to get them.
 */
export function AppsPage() {
  const apps = useLauncherApps();
  const locked = useLockedLauncherApps();
  const settingsPath = useAppSettingsPath();
  const workspace = useErpCurrentWorkspace();
  const { isPersonalMode } = useErpViewerAccess();
  const navigate = useNavigate();
  const searchRef = useRef<HTMLInputElement>(null);
  const name = workspace?.tenantName ?? (isPersonalMode ? 'Linear ERP' : 'Company workspace');
  return (
    <ErpPage
      size="default"
      icon={LayoutGridIcon}
      eyebrow={name}
      title="Apps"
      description="Everything in your workspace. Pick an app to open it, or pin the ones you use most."
      actions={
        settingsPath && (
          <ButtonLink
            to={settingsPath}
            variant="quiet"
            icon={<Settings2Icon aria-hidden="true" className="size-4" />}
          >
            Manage apps
          </ButtonLink>
        )
      }
    >
      <AppLauncherGrid
        apps={apps}
        searchRef={searchRef}
        locked={
          locked && {
            ...locked,
            href: locked.reason === 'workspace' ? ERP_PATHS.workspaces : settingsPath,
          }
        }
        onOpen={(href) => (isErpOnlyHref(href) ? navigate(href) : navigateToAppUrl(href))}
      />
    </ErpPage>
  );
}
