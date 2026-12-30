import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { ArrowRightIcon, LockIcon } from 'lucide-react';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import type { ProjectDoc, ProjectSummary } from '../lib/types';
import { AppHeader } from '../components/app/AppHeader';
import { navigateTo } from '../components/app/appNavigation';
import { focusableElements } from '../hooks/useModalDialog';
import {
  STORAGE_BUDGET_BYTES,
  estimateUsageBytes,
  readJson,
  storageWritable,
  writeJson,
} from '../lib/storage';
import { listProjects } from '../store/persistence';
import { useProjectStore } from '../store/projectStore';
import { subscribeProjects } from '../store/projectActions';
import { listCustomTemplates, subscribeCustomTemplates } from '../templates/customTemplates';
import {
  DASHBOARD_PREFS_KEY,
  SEARCH_THRESHOLD,
  blockStrayFileDrop,
  checklistSignals,
  deriveChecklist,
  normalizeDashboardPrefs,
  shortcutFor,
  showsWorkspaceCard,
  summarizeWorkspace,
  withLiveSummary,
  type ChecklistStepId,
  type DashboardPrefs,
} from './dashboardData';
import { useProjectDocCache } from './projectDocs';
import {
  deleteFromCard,
  duplicateFromCard,
  exportFromCard,
  openFromCard,
  renameFromCard,
  type DashboardToast,
} from './cardActions';
import { importProjectFile } from './importProject';
import { appLink } from './navLink';
import { DashboardHero } from './DashboardHero';
import { DashboardToastRegion, toastTimeout, type ShownToast } from './DashboardToast';
import { QuickStarts } from './QuickStartGrid';
import { RecentProjects } from './RecentProjects';
import { MyTemplates, TemplatesForYou } from './TemplateRows';
import { GettingStarted } from './GettingStarted';
import { BrandKitCard, ImportProjectCard, WhatsNew, WorkspaceOverview } from './RailCards';
import { CustomizeCard } from './CustomizeCard';
import './dashboard.css';
import './studioProjects.css';

export { DashboardToastCard, DashboardToastRegion, toastTimeout } from './DashboardToast';

const SCANNED_PROJECTS = 30;

export function DashboardPage({
  banner,
  projectSearch,
}: {
  banner?: ReactNode | undefined;
  /** The project search and its setter when the page keeps it (in the URL). */
  projectSearch?: readonly [string, (query: string) => void] | undefined;
}) {
  const meta = useProjectStore((state) => state.meta);
  const nodes = useProjectStore((state) => state.nodes);
  const products = useProjectStore((state) => state.products);
  const productOrder = useProjectStore((state) => state.productOrder);
  const sheet = useProjectStore((state) => state.sheet);
  const settings = useProjectStore((state) => state.settings);

  const [stored, setStored] = useState<ProjectSummary[]>(() => listProjects());
  const [customTemplates, setCustomTemplates] = useState(() => listCustomTemplates());
  const [usageBytes, setUsageBytes] = useState(() => estimateUsageBytes());
  const [writable, setWritable] = useState(() => storageWritable());
  const [prefs, setPrefs] = useState<DashboardPrefs>(() =>
    readJson(DASHBOARD_PREFS_KEY, normalizeDashboardPrefs),
  );
  const [now, setNow] = useState(() => Date.now());
  const [toast, setToast] = useState<ShownToast | null>(null);
  const [toastHeld, setToastHeld] = useState(false);
  const [highlightId, setHighlightId] = useState<string | null>(null);
  const [showSuggestions, setShowSuggestions] = useScreenPref<boolean>('suggestions', true);
  const [showNews, setShowNews] = useScreenPref<boolean>('whats-new', true);
  const projectView = useScreenPref<'grid' | 'list'>('recent-projects-view', 'grid', {
    allowed: ['grid', 'list'],
  });

  const searchRef = useRef<HTMLInputElement>(null);
  const importInputRef = useRef<HTMLInputElement>(null);
  const railRef = useRef<HTMLElement>(null);

  const refresh = useCallback(() => {
    setStored(listProjects());
    setUsageBytes(estimateUsageBytes());
    setWritable(storageWritable());
  }, []);

  const notify = useCallback((next: DashboardToast) => {
    setToastHeld(false);
    setToast({ ...next, key: Date.now() });
  }, []);

  const dismissToast = useCallback(() => {
    setToastHeld(false);
    setToast(null);
  }, []);

  useEffect(() => subscribeProjects(refresh), [refresh]);

  useEffect(
    () =>
      subscribeCustomTemplates((templates) => {
        setCustomTemplates(templates);
        setUsageBytes(estimateUsageBytes());
        setWritable(storageWritable());
      }),
    [],
  );

  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 60_000);
    return () => window.clearInterval(timer);
  }, []);

  useEffect(() => {
    const timeout = toastTimeout(toast, toastHeld);
    if (timeout === null) return;
    const timer = window.setTimeout(() => setToast(null), timeout);
    return () => window.clearTimeout(timer);
  }, [toast, toastHeld]);

  useEffect(() => {
    if (!highlightId) return;
    const timer = window.setTimeout(() => setHighlightId(null), 2400);
    return () => window.clearTimeout(timer);
  }, [highlightId]);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      const shortcut = shortcutFor(event);
      if (shortcut === 'search' && searchRef.current) {
        event.preventDefault();
        searchRef.current.focus();
        searchRef.current.select();
      } else if (shortcut === 'new') {
        event.preventDefault();
        navigateTo('templates');
      }
    };
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, []);

  useEffect(() => {
    window.addEventListener('dragover', blockStrayFileDrop);
    window.addEventListener('drop', blockStrayFileDrop);
    return () => {
      window.removeEventListener('dragover', blockStrayFileDrop);
      window.removeEventListener('drop', blockStrayFileDrop);
    };
  }, []);

  const liveDoc = useMemo<ProjectDoc>(
    () => ({ meta, nodes, products, productOrder, sheet, settings }),
    [meta, nodes, products, productOrder, sheet, settings],
  );

  const isPersisted = stored.some((summary) => summary.id === meta.id);
  const projects = useMemo(
    () =>
      withLiveSummary(
        stored,
        isPersisted
          ? {
              id: meta.id,
              name: meta.name,
              updatedAt: meta.updatedAt,
              labelCount: nodes.length,
              productCount: productOrder.length,
            }
          : null,
      ),
    [stored, isPersisted, meta, nodes.length, productOrder.length],
  );

  const projectDocCache = useProjectDocCache();
  const scannedDocs = useMemo(() => {
    const docs: ProjectDoc[] = [liveDoc];
    for (const summary of projects.slice(0, SCANNED_PROJECTS)) {
      if (summary.id === meta.id) continue;
      const doc = projectDocCache.get(summary.id, summary.updatedAt);
      if (doc) docs.push(doc);
    }
    return docs;
  }, [projectDocCache, projects, liveDoc, meta.id]);

  const workspace = useMemo(
    () =>
      summarizeWorkspace(
        projects,
        customTemplates.length,
        usageBytes,
        STORAGE_BUDGET_BYTES,
        writable,
      ),
    [projects, customTemplates.length, usageBytes, writable],
  );

  const checklist = useMemo(
    () =>
      deriveChecklist(
        checklistSignals({
          docs: scannedDocs,
          designCount: workspace.designs,
          customTemplateCount: customTemplates.length,
        }),
      ),
    [scannedDocs, workspace.designs, customTemplates.length],
  );

  const updatePrefs = (patch: Partial<DashboardPrefs>) => {
    setPrefs((current) => {
      const next = { ...current, ...patch };
      writeJson(DASHBOARD_PREFS_KEY, next);
      return next;
    });
  };

  const openProject = async (id: string) => {
    const result = await openFromCard(id);
    if (result.opened) {
      navigateTo('editor');
    } else if (result.toast) {
      projectDocCache.forget(id);
      refresh();
      notify(result.toast);
    }
  };

  const duplicateProject = (id: string): string | null => {
    const result = duplicateFromCard(id);
    refresh();
    notify(result.toast);
    if (result.copyId) setHighlightId(result.copyId);
    return result.copyId;
  };

  const exportProject = (id: string) => notify(exportFromCard(id));

  const renameProject = (id: string, name: string) => {
    const failure = renameFromCard(id, name);
    projectDocCache.forget(id);
    refresh();
    if (failure) notify(failure);
  };

  const deleteProject = (id: string) => {
    const source = projects.find((summary) => summary.id === id);
    const result = deleteFromCard(id, source?.name);
    projectDocCache.forget(id);
    refresh();
    notify(result.toast);
  };

  const dismissChecklist = () => {
    updatePrefs({ checklistDismissed: true });
    // The checklist leaves with the button that dismissed it, so the rail's
    // next control takes focus rather than the page body.
    window.requestAnimationFrame(() => {
      const rail = railRef.current;
      const active = document.activeElement;
      if (!rail || (active && active !== document.body)) return;
      focusableElements(rail)[0]?.focus();
    });
  };

  const newProject = () => navigateTo('templates', '?new=1');

  const importFile = async (file: File) => {
    const result = await importProjectFile(file);
    if (result.ok) navigateTo('editor');
    return result;
  };

  const runChecklistStep = (step: ChecklistStepId) => {
    if (step === 'design') navigateTo('templates');
    else if (step === 'bind') navigateTo('editor', '?open=import');
    else if (step === 'brand') navigateTo('editor', '?open=brand');
    else navigateTo('editor');
  };

  const lastProject = projects[0] ?? null;

  return (
    <div className="dash">
      <AppHeader current="home" />
      {banner}
      <section className="dash__main" aria-label="Price tag projects">
        <DashboardHero
          now={now}
          settings={settings}
          lastProject={lastProject}
          onOpenProject={(id) => void openProject(id)}
          onImport={() => importInputRef.current?.click()}
        />

        <section className="dash-section" aria-labelledby="dash-quick-title">
          <div className="dash-section__header">
            <h2 id="dash-quick-title" className="dash-section__title">
              Start something new
            </h2>
            <a className="dash-link" {...appLink('templates')}>
              Browse all templates
              <ArrowRightIcon
                size={14}
                strokeWidth={2}
                aria-hidden="true"
                className="pt-flip-rtl"
              />
            </a>
          </div>
          <QuickStarts />
        </section>

        <div className="dash-layout">
          <div className="dash-layout__main">
            <RecentProjects
              projects={projects}
              currentId={meta.id}
              liveDoc={liveDoc}
              now={now}
              highlightId={highlightId}
              writable={workspace.writable}
              searchRef={searchRef}
              search={projectSearch}
              view={projectView}
              onOpen={(id) => void openProject(id)}
              onDuplicate={duplicateProject}
              onExport={exportProject}
              onRename={renameProject}
              onDelete={deleteProject}
              onNewProject={newProject}
              onImport={() => importInputRef.current?.click()}
            />
            {showSuggestions ? <TemplatesForYou settings={settings} /> : null}
            {customTemplates.length > 0 ? (
              <MyTemplates templates={customTemplates} settings={settings} now={now} />
            ) : null}
            {showNews ? (
              <WhatsNew
                expanded={prefs.whatsNewExpanded}
                onToggle={() => updatePrefs({ whatsNewExpanded: !prefs.whatsNewExpanded })}
              />
            ) : null}
          </div>
          <aside ref={railRef} className="dash-layout__rail" aria-label="Workspace">
            {prefs.checklistDismissed ? null : (
              <GettingStarted
                checklist={checklist}
                onDismiss={dismissChecklist}
                onAction={runChecklistStep}
              />
            )}
            {showsWorkspaceCard(workspace) ? <WorkspaceOverview summary={workspace} /> : null}
            <BrandKitCard settings={settings} onEdit={() => navigateTo('editor', '?open=brand')} />
            <ImportProjectCard inputRef={importInputRef} onFile={importFile} />
            <CustomizeCard
              shown={{
                checklist: !prefs.checklistDismissed,
                suggestions: showSuggestions,
                news: showNews,
              }}
              onChange={(block, show) => {
                if (block === 'checklist') updatePrefs({ checklistDismissed: !show });
                else if (block === 'suggestions') setShowSuggestions(show);
                else setShowNews(show);
              }}
            />
          </aside>
        </div>
      </section>

      <footer className="dash-footer">
        <p className="dash-footer__privacy">
          <LockIcon size={13} strokeWidth={2.2} aria-hidden="true" />
          Projects save in this browser and sync to your account when you’re signed in.
        </p>
        <p className="dash-footer__keys" aria-hidden="true">
          <kbd>N</kbd> new design
          {projects.length > SEARCH_THRESHOLD ? (
            <>
              {' '}
              <kbd>/</kbd> search projects
            </>
          ) : null}
        </p>
        <p className="dash-footer__credit">
          Made by{' '}
          <a href="https://linearbits.com" target="_blank" rel="noreferrer">
            linearbits
          </a>
        </p>
      </footer>

      <DashboardToastRegion toast={toast} onDismiss={dismissToast} onHoldChange={setToastHeld} />
    </div>
  );
}
