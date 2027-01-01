import type { ReactNode } from 'react';
import {
  BriefcaseBusinessIcon,
  Building2Icon,
  GlobeIcon,
  HomeIcon,
  ServerCogIcon,
  SettingsIcon,
} from 'lucide-react';
import {
  SidebarControlMenu,
  SidebarFrame,
  SidebarGroup,
  type SidebarBehavior,
} from '@linearbits/sdk/ui';
import { platformAdminUrl } from '@/lib/adminUrl';
import { ERP_PATHS } from '@erp/erpPaths';
import { useErpSession } from '@erp/hooks/useErpSession';
import { useErpCurrentWorkspace } from '@erp/hooks/useErpWorkspaces';
import { ErpSidebarHelpPopover } from './ErpSidebarHelpPopover';
import { RailLink } from './ErpSidebarLinks';
import { ProductSwitcher } from './ProductSwitcher';

/**
 * Calm Supabase-style left rail shown on `/erp/workspaces` before entering
 * an active company workspace: swaps the 15+ record modules for clean
 * directory navigation.
 */
export function WorkspaceDirectoryRail({
  collapsed,
  showTooltips = collapsed,
  isGuest,
  hasLearn,
  hasCareer,
  erpEnabled,
  canOpenAdmin,
  canLaunchPlatformAdmin,
  sidebarBehavior = 'expandable',
  autoCollapsed = false,
  navRef,
  onChangeBehavior,
  onPopoverOpenChange,
  onNavigate,
  onSelect,
}: {
  readonly collapsed: boolean;
  readonly showTooltips?: boolean | undefined;
  readonly isGuest: boolean;
  readonly hasLearn: boolean;
  readonly hasCareer: boolean;
  readonly erpEnabled: boolean;
  readonly canOpenAdmin: boolean;
  readonly canLaunchPlatformAdmin: boolean;
  readonly sidebarBehavior?: SidebarBehavior | undefined;
  readonly autoCollapsed?: boolean | undefined;
  readonly navRef: React.RefObject<HTMLElement | null>;
  readonly onChangeBehavior?: ((next: SidebarBehavior) => void) | undefined;
  readonly onPopoverOpenChange?: ((open: boolean) => void) | undefined;
  readonly onNavigate?: (() => void) | undefined;
  readonly onSelect: (href: string) => void;
}) {
  const session = useErpSession();
  const activeWorkspace = useErpCurrentWorkspace();
  const readyWorkspace = session.status === 'ready' ? activeWorkspace : undefined;

  const footer: ReactNode = (
    <>
      {onChangeBehavior ? (
        <SidebarControlMenu
          value={sidebarBehavior}
          onChange={onChangeBehavior}
          autoCollapsed={autoCollapsed}
          onOpenChange={onPopoverOpenChange}
        />
      ) : null}
      <ErpSidebarHelpPopover
        collapsed={collapsed}
        showTooltips={showTooltips}
        onNavigate={onNavigate}
        onOpenChange={onPopoverOpenChange}
      />
    </>
  );

  return (
    <SidebarFrame
      collapsed={collapsed}
      label="Workspace directory"
      navRef={navRef}
      header={
        <ProductSwitcher
          activeProduct="erp"
          collapsed={collapsed}
          showTooltips={showTooltips}
          isGuest={isGuest}
          hasLearn={hasLearn}
          hasCareer={hasCareer}
          erpEnabled={erpEnabled}
          canOpenAdmin={canOpenAdmin}
          canLaunchPlatformAdmin={canLaunchPlatformAdmin}
          onSelect={onSelect}
          onOpenChange={onPopoverOpenChange}
        />
      }
      footer={footer}
    >
      <SidebarGroup label="Directory" collapsed={collapsed} hideLabel>
        <ul aria-label="Workspace directory" className="flex flex-col gap-0.5">
          <li>
            <RailLink
              label="Home"
              icon={HomeIcon}
              href={ERP_PATHS.workspace}
              exact
              hue="indigo"
              collapsed={collapsed}
              showTooltips={showTooltips}
              onSelect={onSelect}
            />
          </li>
          <li>
            <RailLink
              label="Workspaces"
              icon={Building2Icon}
              href={ERP_PATHS.workspaces}
              exact
              hue="indigo"
              collapsed={collapsed}
              showTooltips={showTooltips}
              onSelect={onSelect}
            />
          </li>
          {readyWorkspace ? (
            <li>
              <RailLink
                label={readyWorkspace.tenantName}
                icon={BriefcaseBusinessIcon}
                href={ERP_PATHS.workspace}
                exact
                hue="teal"
                collapsed={collapsed}
                showTooltips={showTooltips}
                onSelect={onSelect}
              />
            </li>
          ) : null}
          <li>
            <RailLink
              label="Product site"
              icon={GlobeIcon}
              href={ERP_PATHS.publicSite}
              exact
              hue="slate"
              collapsed={collapsed}
              showTooltips={showTooltips}
              onSelect={onSelect}
            />
          </li>
          {!isGuest && canLaunchPlatformAdmin ? (
            <li>
              <RailLink
                label="Platform Admin"
                icon={ServerCogIcon}
                href={platformAdminUrl()}
                hue="amber"
                collapsed={collapsed}
                showTooltips={showTooltips}
                onSelect={onSelect}
              />
            </li>
          ) : null}
          {!isGuest ? (
            <li>
              <RailLink
                label="Account"
                icon={SettingsIcon}
                href="/account"
                hue="slate"
                collapsed={collapsed}
                showTooltips={showTooltips}
                onSelect={onSelect}
              />
            </li>
          ) : null}
        </ul>
      </SidebarGroup>
    </SidebarFrame>
  );
}
