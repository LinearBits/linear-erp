import { useEffect, useMemo } from 'react';
import { nounInSentence } from '@erp/kit/entity';
import { getAdminUrl } from '@/lib/adminUrl';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { filterModulesForProductMode, productModeForPathname } from '@/lib/navigation/productMode';
import { useAppPathname, useAppSearch } from '@/lib/navigation/useAppLocation';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { useSavedTemplates } from '@/lib/templates';
import {
  setPlatformPaletteCommands,
  type PlatformPaletteCommand,
} from '@/lib/search/platformModulePalette';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useAuthOptional } from '@/platform/session/authContext';
import {
  fetchRuleIndex,
  fetchWorkflowIndex,
  ruleStudioPath,
  workflowDesignerPath,
} from '@erp/components/automationIndex';
import { ERP_PATHS, erpModulePath } from '@erp/erpPaths';
import { openErpRoleAccess } from '@erp/hooks/erpEvents';
import { useCommandMenuHistory } from '@erp/hooks/useCommandMenuHistory';
import { usePlatformHostValue } from '@erp/hooks/useErpHost';
import { useErpBootstrap, useErpCan, useErpSession } from '@erp/hooks/useErpSession';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { useErpWorkspaces } from '@erp/hooks/useErpWorkspaces';
import { recordTemplateSurface, withTemplate } from '@erp/kit/templateLinks';
import { ERP_MENU, isErpModuleEnabled } from './moduleMenu';
import { isErpOnlyHref, opensOutsideErp, screenCreateHref, searchScreens } from './screens';

/**
 * Publishes every accessible PlatformModule screen, "New <entity>" action,
 * module command, and Admin Console shortcut into the ONE unified `⌘K` palette
 * (`GlobalSearchDialog`). Mounted lazily only while `⌘K` is open. With the
 * Workflows module open to the viewer, every business rule and workflow of
 * the workspace is a command too, so any of them is one search away.
 */
export function PlatformPaletteSync() {
  const runtime = useAppRuntime();
  const pathname = useAppPathname();
  const search = useAppSearch();
  const productMode = productModeForPathname(pathname, search);
  const auth = useAuthOptional();
  const session = useErpSession();
  const bootstrap = useErpBootstrap();
  const can = useErpCan();
  const viewerAccess = useErpViewerAccess();
  const directory = useErpWorkspaces({ background: true });
  const host = usePlatformHostValue('palette');
  const tenantId = session.status === 'ready' ? session.selection.tenantId : null;
  const { history, pushHistory, clearHistory } = useCommandMenuHistory(tenantId);
  const { saved } = useSavedTemplates('erp');

  const enabled = bootstrap.data?.enabledModules;
  const guest = viewerAccess.isGuest;
  const canOpenAdmin = viewerAccess.canOpenAdmin;
  const canLaunchPlatform = directory.data?.canLaunchPlatformAdmin === true && !auth?.impersonating;
  const modeModules = useMemo(
    () => filterModulesForProductMode(ERP_MENU, productMode),
    [productMode],
  );
  const automationOpen =
    productMode === 'erp' &&
    !guest &&
    can('workflows:view') &&
    modeModules.some(
      (m) => m.id === 'workflow' && isErpModuleEnabled(m, enabled) && viewerAccess.canViewModule(m),
    );
  // The rule catalog needs workflowlogic:view, which a workflow viewer may not have.
  const rulesOpen = automationOpen && can('workflowlogic:view');
  const rules = useErpResource(rulesOpen ? 'palette:automation:rules' : null, (signal) =>
    fetchRuleIndex(signal),
  );
  const workflows = useErpResource(
    automationOpen ? 'palette:automation:workflows' : null,
    (signal) => fetchWorkflowIndex(signal),
  );

  const commands = useMemo<readonly PlatformPaletteCommand[]>(() => {
    const out: PlatformPaletteCommand[] = [];

    if (!guest) {
      if (productMode === 'erp') {
        out.push({
          id: 'platform-apps',
          label: 'Apps',
          hint: 'All apps',
          keywords: ['apps', 'launcher', 'all apps', 'modules', 'switch app'],
          run: () => navigateToAppUrl(ERP_PATHS.apps),
        });
        out.push({
          id: 'platform-role-access',
          label: 'My roles & permissions',
          hint: 'Access inspector',
          keywords: ['role', 'permissions', 'access', 'rbac', 'what can i do', 'security'],
          run: () => openErpRoleAccess(),
        });
        if (canLaunchPlatform) {
          out.push({
            id: 'platform-admin:erp',
            label: 'ERP platform',
            hint: 'Admin',
            keywords: ['admin', 'erp', 'platform', 'tenants'],
            run: () => navigateToAppUrl(getAdminUrl('erp')),
          });
        }
      }
      if (productMode === 'learn' && canOpenAdmin) {
        out.push({
          id: 'platform-admin:console',
          label: 'Admin console',
          hint: 'Admin',
          keywords: ['admin', 'console', 'platform', 'back office'],
          run: () => navigateToAppUrl(getAdminUrl()),
        });
      }
    }

    const visible = modeModules.filter(
      (m) =>
        isErpModuleEnabled(m, enabled) &&
        viewerAccess.canViewModule(m) &&
        (!guest || opensOutsideErp(m)),
    );

    const screens = searchScreens(visible, can, enabled, '', viewerAccess.canViewPage);
    for (const screen of screens) {
      if (guest && isErpOnlyHref(screen.href)) continue;
      const context =
        screen.label === screen.module.title ? screen.module.category : screen.module.title;
      out.push({
        id: `mod-screen:${screen.href}`,
        label: screen.label,
        hint: context,
        keywords: [
          screen.module.id,
          screen.module.title,
          screen.module.category,
          ...(screen.hint ? [screen.hint] : []),
        ],
        run: () => navigateToAppUrl(screen.href),
      });
      const surface = screen.surface;
      const createHref = guest
        ? undefined
        : screenCreateHref(screen, can, enabled, viewerAccess.canViewPage);
      if (surface && createHref) {
        out.push({
          id: `mod-create:${screen.href}`,
          label: `New ${nounInSentence(surface.noun)}`,
          hint: screen.module.title,
          keywords: ['new', 'create', 'add', surface.noun, surface.title, screen.module.title],
          run: () => navigateToAppUrl(createHref),
        });
        // A page of its own does not read the choice from the address.
        const templates = surface.createPage ? [] : (saved ?? []);
        for (const { library, template } of templates) {
          if (library.surface !== recordTemplateSurface(surface)) continue;
          out.push({
            id: `mod-template:${template.id}`,
            label: `New ${nounInSentence(surface.noun)}: ${template.title}`,
            hint: 'Your template',
            keywords: ['template', 'new', 'create', surface.noun, surface.title, template.title],
            run: () => navigateToAppUrl(withTemplate(createHref, template.id)),
          });
        }
      }
    }

    for (const mod of visible) {
      for (const cmd of mod.commands ?? []) {
        if ((cmd.access === 'signed-in' || cmd.access === 'admin') && guest) continue;
        if (cmd.access === 'admin' && !canOpenAdmin) continue;
        if (cmd.featureFlag && !host.isFlagEnabled(cmd.featureFlag)) continue;
        out.push({
          id: `mod-cmd:${mod.id}:${cmd.id}`,
          label: cmd.title,
          hint: cmd.subtitle ?? mod.title,
          keywords: [...(cmd.keywords ?? []), mod.id, mod.title, mod.category],
          run: () => {
            void cmd.run(host);
          },
        });
      }
    }

    if (automationOpen) {
      if (can('workflowlogic:edit')) {
        out.push({
          id: 'automation:new-rule',
          label: 'Add a rule',
          hint: 'Before a record or an action',
          keywords: ['business rule', 'decision table', 'refuse', 'allow', 'fill in', 'logic'],
          run: () => navigateToAppUrl(`${erpModulePath('workflow', 'logic')}?new=rule`),
        });
        out.push({
          id: 'automation:new-decision-tree',
          label: 'New decision tree',
          hint: 'Business rules',
          keywords: ['decision tree', 'decision table', 'rule', 'switch', 'branch', 'logic'],
          run: () => navigateToAppUrl(`${erpModulePath('workflow', 'logic')}?new=tree`),
        });
      }
      for (const rule of rules.data ?? []) {
        out.push({
          id: `automation:rule:${rule.key}`,
          label: rule.title,
          hint: 'Business rule',
          keywords: [
            rule.key,
            rule.module,
            'business rule',
            'decision table',
            'decision tree',
            'logic',
            ...(rule.description ? [rule.description] : []),
          ],
          run: () => navigateToAppUrl(ruleStudioPath(rule.key)),
        });
      }
      for (const wf of workflows.data ?? []) {
        out.push({
          id: `automation:workflow:${wf.id}`,
          label: wf.name,
          hint: wf.enabled ? 'Workflow' : 'Workflow · paused',
          keywords: ['workflow', 'automation', wf.trigger],
          run: () => navigateToAppUrl(workflowDesignerPath(wf.id)),
        });
      }
    }

    const wrapped = out.map((cmd) => ({
      ...cmd,
      run: () => {
        pushHistory(cmd.id);
        return cmd.run();
      },
    }));

    if (history.length === 0) return wrapped;
    const byId = new Map(wrapped.map((cmd) => [cmd.id, cmd]));
    const recentItems: PlatformPaletteCommand[] = [];
    const seen = new Set<string>();
    for (const id of history) {
      const found = byId.get(id);
      if (found && !seen.has(id)) {
        seen.add(id);
        recentItems.push({
          ...found,
          hint: found.hint ? `Recent · ${found.hint}` : 'Recent',
        });
      }
    }
    if (recentItems.length === 0) return wrapped;
    return [
      ...recentItems,
      {
        id: 'platform-clear-recent-commands',
        label: 'Clear recent commands',
        hint: 'Command palette',
        keywords: ['recent', 'history', 'clear', 'palette'],
        run: () => clearHistory(),
      },
      ...wrapped.filter((cmd) => !seen.has(cmd.id)),
    ];
  }, [
    guest,
    productMode,
    modeModules,
    canOpenAdmin,
    canLaunchPlatform,
    enabled,
    viewerAccess,
    can,
    host,
    automationOpen,
    rules.data,
    workflows.data,
    saved,
    history,
    pushHistory,
    clearHistory,
  ]);

  useEffect(() => {
    setPlatformPaletteCommands(commands, runtime);
  }, [commands, runtime]);

  return null;
}
