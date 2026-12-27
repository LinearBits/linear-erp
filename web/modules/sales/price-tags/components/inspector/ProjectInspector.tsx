import { Fragment, useEffect, useMemo, useState } from 'react';
import { HardDriveIcon, PlusIcon, TriangleAlertIcon } from 'lucide-react';
import { formatDecimal } from '@erp/kit/format';
import { requestConfirm } from '@/lib/chrome/confirmDialogStore';
import { countLabel as plural } from '@/lib/utils/plural';
import type { ProjectSettings, ProjectSummary } from '../../lib/types';
import { useProjectStore } from '../../store/projectStore';
import { listProjects } from '../../store/persistence';
import {
  deleteProjectById,
  dropMissingProject,
  duplicateProjectById,
  openProjectById,
  renameProjectById,
  startNewProject,
  storageLevel,
  subscribeProjects,
} from '../../store/projectActions';
import { estimateUsageBytes, STORAGE_BUDGET_BYTES, storageNote } from '../../lib/storage';
import {
  CURRENCIES,
  CURRENCY_OPTIONS,
  SUGGESTED_VAT_RATES,
  formatVatRate,
} from '../../lib/pricing';
import {
  SHORTCUT_GROUPS,
  detectShortcutPlatform,
  formatShortcut,
  pluralize,
  type ShortcutPlatform,
} from '../editor/editorChrome';
import { InspectorSection, NumberField, TextField, ToggleRow, openSection } from './controls';
import { ProjectRow } from './ProjectRow';
import { ProjectVariablesSection } from './ProjectVariables';
import './projectInspector.css';
import type { JSX } from 'react';

const STORAGE_SECTION_ID = 'project.storage';

const VISIBLE_PROJECTS = 6;
const NOTICE_MS = 4000;

const LOCALE_OPTIONS: ReadonlyArray<{ id: string; name: string }> = [
  { id: 'en-EG', name: 'English (Egypt)' },
  { id: 'ar-EG', name: 'Arabic (Egypt)' },
  { id: 'en-US', name: 'English (US)' },
  { id: 'en-GB', name: 'English (UK)' },
  { id: 'de-DE', name: 'German' },
  { id: 'fr-FR', name: 'French' },
  { id: 'ar-SA', name: 'Arabic (Saudi Arabia)' },
  { id: 'ar-AE', name: 'Arabic (UAE)' },
  { id: 'ar-MA', name: 'Arabic (Morocco)' },
  { id: 'ar-JO', name: 'Arabic (Jordan)' },
  { id: 'ar-KW', name: 'Arabic (Kuwait)' },
  { id: 'ar-QA', name: 'Arabic (Qatar)' },
  { id: 'ar-BH', name: 'Arabic (Bahrain)' },
  { id: 'ar-OM', name: 'Arabic (Oman)' },
];

const CHARM_OPTIONS: ReadonlyArray<{
  value: ProjectSettings['charmEnding'];
  label: string;
}> = [
  { value: 'none', label: 'None' },
  { value: '0.99', label: '.99' },
  { value: '0.95', label: '.95' },
  { value: '0.90', label: '.90' },
  { value: '0.00', label: '.00' },
];

const BASIS_OPTIONS: ReadonlyArray<{
  value: ProjectSettings['unitPriceBasis'];
  label: string;
}> = [
  { value: 'kg', label: 'Per kg' },
  { value: '100g', label: 'Per 100 g' },
  { value: 'l', label: 'Per liter' },
  { value: '100ml', label: 'Per 100 ml' },
];

/** Every row of the shared shortcut reference, keys spelled for the platform. */
export function projectShortcutRows(
  platform: ShortcutPlatform,
): Array<{ keys: string[]; label: string }> {
  return SHORTCUT_GROUPS.flatMap((group) =>
    group.entries.map((entry) => ({
      keys: entry.keys.map((combo) => formatShortcut(combo, platform)),
      label: entry.label,
    })),
  );
}

const SHORTCUT_ROWS = projectShortcutRows(detectShortcutPlatform());

function formatUsage(bytes: number): string {
  const kb = bytes / 1024;
  if (kb >= 1024) return `${formatDecimal(kb / 1024, 1)} MB`;
  return `${Math.round(kb)} KB`;
}

function useMinuteClock(): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 60_000);
    return () => window.clearInterval(timer);
  }, []);
  return now;
}

interface Notice {
  tone: 'info' | 'error';
  text: string;
}

export function ProjectInspector(): JSX.Element {
  const settings = useProjectStore((state) => state.settings);
  const setSettings = useProjectStore((state) => state.setSettings);
  const setCurrency = useProjectStore((state) => state.setCurrency);
  const meta = useProjectStore((state) => state.meta);
  const labelCount = useProjectStore((state) => state.nodes.length);
  const productCount = useProjectStore((state) => state.productOrder.length);
  const saveFailed = useProjectStore((state) => state.saveFailed);

  const [projects, setProjects] = useState<ProjectSummary[]>(() => listProjects());
  const [usageBytes, setUsageBytes] = useState<number>(() => estimateUsageBytes());
  const [showAll, setShowAll] = useState(false);
  const [renamingId, setRenamingId] = useState<string | null>(null);
  const [freshId, setFreshId] = useState<string | null>(null);
  const [notice, setNotice] = useState<Notice | null>(null);
  const now = useMinuteClock();

  useEffect(() => {
    const refresh = () => {
      setProjects(listProjects());
      setUsageBytes(estimateUsageBytes());
    };
    refresh();
    return subscribeProjects(refresh);
  }, [meta.id]);

  useEffect(() => {
    if (!notice) return;
    const timer = window.setTimeout(() => setNotice(null), NOTICE_MS);
    return () => window.clearTimeout(timer);
  }, [notice]);

  // A failed save is never left inside a collapsed section.
  useEffect(() => {
    if (saveFailed) openSection(STORAGE_SECTION_ID);
  }, [saveFailed]);

  const rows = useMemo<ProjectSummary[]>(() => {
    const current: ProjectSummary = {
      id: meta.id,
      name: meta.name,
      updatedAt: meta.updatedAt,
      labelCount,
      productCount,
    };
    return [current, ...projects.filter((project) => project.id !== meta.id)];
  }, [projects, meta, labelCount, productCount]);

  const visibleRows = showAll ? rows : rows.slice(0, VISIBLE_PROJECTS);

  const openProject = async (id: string) => {
    setRenamingId(null);
    if (await openProjectById(id)) {
      setNotice(null);
    } else if (dropMissingProject(id)) {
      setProjects(listProjects());
      setNotice({
        tone: 'error',
        text: "Couldn't open — that project is no longer in this browser.",
      });
    }
  };

  const duplicate = (summary: ProjectSummary) => {
    const id = duplicateProjectById(summary.id);
    if (!id) {
      setNotice({
        tone: 'error',
        text: "Couldn't duplicate — browser storage may be full.",
      });
      return;
    }
    const copy = listProjects().find((project) => project.id === id);
    setFreshId(id);
    setShowAll(true);
    setNotice({
      tone: 'info',
      text: `Duplicated as “${copy?.name ?? `${summary.name} copy`}”.`,
    });
  };

  const remove = async (summary: ProjectSummary) => {
    const isCurrent = summary.id === meta.id;
    const next = projects.some((project) => project.id !== summary.id)
      ? 'Your most recent other project will open.'
      : 'A new sample project will open, unsaved until you edit it.';
    const confirmed = await requestConfirm({
      title: `Delete “${summary.name}”?`,
      body: isCurrent ? `This cannot be undone. ${next}` : 'This cannot be undone.',
      confirmLabel: 'Delete project',
    });
    if (!confirmed) return;
    const deleted = deleteProjectById(summary.id);
    setProjects(listProjects());
    setUsageBytes(estimateUsageBytes());
    setNotice(
      deleted
        ? { tone: 'info', text: `Deleted “${summary.name}”.` }
        : {
            tone: 'error',
            text: "Couldn't delete — this browser can't save changes right now.",
          },
    );
  };

  const rename = (id: string, name: string) => {
    const saved = renameProjectById(id, name);
    const missing = !saved && dropMissingProject(id);
    setRenamingId(null);
    setProjects(listProjects());
    if (saved) return;
    setNotice({
      tone: 'error',
      text: missing
        ? "Couldn't rename — that project is no longer in this browser."
        : "Couldn't save the new name — browser storage may be full.",
    });
  };

  const createProject = async () => {
    if (await startNewProject({ confirm: true })) setNotice(null);
  };

  const usagePct = Math.min(100, (usageBytes / STORAGE_BUDGET_BYTES) * 100);
  const level = storageLevel(usageBytes, STORAGE_BUDGET_BYTES, !saveFailed);

  return (
    <div className="inspector">
      <header className="panel__header">
        <h2 className="panel__title">Project</h2>
      </header>

      <InspectorSection
        id="project.store"
        title="Store settings"
        summary={[settings.currency, settings.storeName?.trim()].filter(Boolean).join(' · ')}
      >
        <label className="field">
          <span>Currency</span>
          <select
            value={settings.currency}
            onChange={(event) => setCurrency(event.target.value as ProjectSettings['currency'])}
          >
            {CURRENCY_OPTIONS.map((code) => (
              <option key={code} value={code}>
                {CURRENCIES[code].symbol} {CURRENCIES[code].name} ({code})
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>Number format</span>
          <select
            value={settings.locale}
            onChange={(event) => setSettings({ locale: event.target.value })}
          >
            {LOCALE_OPTIONS.map((locale) => (
              <option key={locale.id} value={locale.id}>
                {locale.name}
              </option>
            ))}
          </select>
        </label>
        <TextField
          label="Store name"
          value={settings.storeName ?? ''}
          placeholder="e.g. Nile Market"
          onCommit={(storeName) => setSettings({ storeName })}
        />
        <ToggleRow
          label="Show unit price"
          checked={settings.showUnitPrice}
          onChange={(showUnitPrice) => setSettings({ showUnitPrice })}
        />
        {settings.showUnitPrice && (
          <label className="field">
            <span>Unit price basis</span>
            <select
              value={settings.unitPriceBasis}
              onChange={(event) =>
                setSettings({
                  unitPriceBasis: event.target.value as ProjectSettings['unitPriceBasis'],
                })
              }
            >
              {BASIS_OPTIONS.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </select>
          </label>
        )}
        <label className="field">
          <span>Charm ending</span>
          <select
            value={settings.charmEnding}
            onChange={(event) =>
              setSettings({
                charmEnding: event.target.value as ProjectSettings['charmEnding'],
              })
            }
          >
            {CHARM_OPTIONS.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </select>
        </label>
      </InspectorSection>

      <InspectorSection
        id="project.vat"
        title="VAT"
        summary={settings.vatRate === undefined ? 'Off' : formatVatRate(settings.vatRate)}
      >
        <ToggleRow
          label="Prices include VAT"
          hint="Product prices are entered VAT-inclusive."
          checked={settings.vatRate !== undefined}
          onChange={(on) =>
            setSettings({
              vatRate: on ? (SUGGESTED_VAT_RATES[settings.currency] ?? 0) : undefined,
            })
          }
        />
        {settings.vatRate !== undefined && (
          <NumberField
            label="VAT rate"
            unit="%"
            value={settings.vatRate}
            step={1}
            min={0}
            max={100}
            onCommit={(rate) => setSettings({ vatRate: Math.round(rate * 10) / 10 })}
          />
        )}
        <TextField
          label="VAT note"
          value={settings.taxIncludedNote ?? ''}
          placeholder="شامل الضريبة · Prices include VAT"
          onCommit={(note) => setSettings({ taxIncludedNote: note.trim() ? note : undefined })}
        />
        <p className="inspector__note">
          Insert {'{vatNote}'}, {'{vatRate}'}, {'{priceExVat}'} or {'{vatAmount}'} in text, or set a
          price element to show the price before VAT or the VAT amount. In left-to-right text, put{' '}
          {'{vatRate}'} before any Arabic words so the rate and its % stay together.
        </p>
      </InspectorSection>

      <ProjectVariablesSection />

      <InspectorSection
        id="project.projects"
        title="Projects"
        summary={pluralize(rows.length, 'project')}
      >
        <ul className="project-rows" aria-label="Saved projects">
          {visibleRows.map((project) => (
            <ProjectRow
              key={project.id}
              project={project}
              now={now}
              isCurrent={project.id === meta.id}
              isFresh={project.id === freshId}
              renaming={project.id === renamingId}
              onOpen={() => void openProject(project.id)}
              onRenameStart={() => setRenamingId(project.id)}
              onRenameCancel={() => setRenamingId(null)}
              onRename={(name) => rename(project.id, name)}
              onDuplicate={() => duplicate(project)}
              onDelete={() => void remove(project)}
            />
          ))}
        </ul>
        {rows.length > VISIBLE_PROJECTS && (
          <button
            tabIndex={0}
            type="button"
            className="project-rows__more"
            aria-expanded={showAll}
            onClick={() => setShowAll((value) => !value)}
          >
            {showAll ? 'Show fewer' : `Show all ${plural(rows.length, 'project')}`}
          </button>
        )}
        {rows.length === 1 && (
          <p className="project-rows__hint">
            Every project autosaves here, in this browser. Start another to keep campaigns separate
            and switch between them.
          </p>
        )}
        <p
          className={
            notice?.tone === 'error' ? 'project-rows__notice is-error' : 'project-rows__notice'
          }
          role="status"
          aria-live="polite"
        >
          {notice?.text}
        </p>
        <button
          tabIndex={0}
          type="button"
          className="button button--small project-rows__new"
          onClick={() => void createProject()}
        >
          <PlusIcon size={14} aria-hidden="true" />
          New project
        </button>
      </InspectorSection>

      <InspectorSection
        id={STORAGE_SECTION_ID}
        title="Storage"
        summary={
          saveFailed
            ? 'Not saving'
            : level === 'ok'
              ? formatUsage(usageBytes)
              : `${Math.round(usagePct)}% used`
        }
      >
        {saveFailed && (
          <div className="project-alert" role="alert">
            <TriangleAlertIcon size={14} aria-hidden="true" />
            <p>
              Couldn't save — browser storage may be full. Export a project file or delete old
              projects to avoid losing work.
            </p>
          </div>
        )}
        <div className="storage-card">
          <div className="storage-card__head">
            <HardDriveIcon size={14} aria-hidden="true" />
            <span>Browser storage</span>
            <span className="storage-card__value">
              {formatUsage(usageBytes)} <span>of ~5 MB</span>
            </span>
          </div>
          <div
            className="storage-card__bar"
            role="meter"
            aria-label="Browser storage used"
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={Math.round(usagePct)}
            aria-valuetext={`${formatUsage(usageBytes)} of about 5 MB used`}
          >
            <div
              className="storage-card__fill"
              data-level={level}
              style={{
                transform: `scaleX(${Math.max(usagePct, 1.5) / 100})`,
              }}
            />
          </div>
          <p className="storage-card__note" data-level={level}>
            {level !== 'ok' && <strong>{Math.round(usagePct)}% used. </strong>}
            {storageNote(level)}
          </p>
        </div>
      </InspectorSection>

      <InspectorSection
        id="project.shortcuts"
        title="Shortcuts"
        defaultOpen={false}
        summary={pluralize(SHORTCUT_ROWS.length, 'shortcut')}
      >
        <table className="shortcuts">
          <tbody>
            {SHORTCUT_ROWS.map(({ keys, label }) => (
              <tr key={label}>
                <td>
                  {keys.map((combo, index) => (
                    <Fragment key={combo}>
                      {index > 0 ? ' / ' : null}
                      <kbd>{combo}</kbd>
                    </Fragment>
                  ))}
                </td>
                <td>{label}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </InspectorSection>
    </div>
  );
}
