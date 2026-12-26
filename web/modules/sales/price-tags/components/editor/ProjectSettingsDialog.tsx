import { useEffect, useId, useRef, useState } from 'react';
import {
  CopyIcon,
  DownloadIcon,
  HardDriveIcon,
  KeyboardIcon,
  SettingsIcon,
  StoreIcon,
  Trash2Icon,
  VariableIcon,
  XIcon,
} from 'lucide-react';
import type { CurrencyCode, ProjectSettings, ProjectSummary } from '../../lib/types';
import { useModalDialog } from '../../hooks/useModalDialog';
import { useProjectStore } from '../../store/projectStore';
import { listProjects } from '../../store/persistence';
import {
  deleteProjectById,
  duplicateProjectById,
  storageLevel,
  subscribeProjects,
} from '../../store/projectActions';
import { estimateUsageBytes, STORAGE_BUDGET_BYTES, storageNote } from '../../lib/storage';
import { downloadProjectBackup } from '../../lib/projectBackup';
import { CURRENCIES, CURRENCY_OPTIONS, SUGGESTED_VAT_RATES } from '../../lib/pricing';
import { detectShortcutPlatform, formatShortcut, SHORTCUT_GROUPS } from './editorChrome';
import { ProjectVariablesSection } from '../inspector/ProjectVariables';
import { tooltipProps } from '../app/useTooltip';
import '../inspector/inspector.css';
import './studioTools.css';
import type { JSX } from 'react';

const PLATFORM = detectShortcutPlatform();

export type SettingsTab = 'general' | 'variables' | 'storage' | 'shortcuts';

export interface ProjectSettingsDialogProps {
  open: boolean;
  onClose(): void;
  initialTab?: SettingsTab | undefined;
}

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
  { value: 'l', label: 'Per litre' },
  { value: '100ml', label: 'Per 100 ml' },
];

export function ProjectSettingsDialog({
  open,
  onClose,
  initialTab = 'general',
}: ProjectSettingsDialogProps): JSX.Element | null {
  const [tab, setTab] = useState<SettingsTab>(initialTab);
  const nameInputRef = useRef<HTMLInputElement>(null);

  const meta = useProjectStore((state) => state.meta);
  const settings = useProjectStore((state) => state.settings);
  const renameProject = useProjectStore((state) => state.renameProject);
  const setSettings = useProjectStore((state) => state.setSettings);

  const dialogRef = useModalDialog<HTMLDivElement>(open, onClose, nameInputRef);

  const baseId = useId();

  // Storage state
  const [projects, setProjects] = useState<ProjectSummary[]>(() => (open ? listProjects() : []));
  const [usageBytes, setUsageBytes] = useState(() => (open ? estimateUsageBytes() : 0));
  const [notice, setNotice] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setTab(initialTab);
    setProjects(listProjects());
    setUsageBytes(estimateUsageBytes());
  }, [open, initialTab]);

  useEffect(() => {
    if (!open) return;
    const refresh = () => {
      setProjects(listProjects());
      setUsageBytes(estimateUsageBytes());
    };
    return subscribeProjects(refresh);
  }, [open]);

  if (!open) return null;

  const usagePercent = Math.min(100, Math.round((usageBytes / STORAGE_BUDGET_BYTES) * 100));

  const handleDuplicateProject = (summary: ProjectSummary) => {
    const copyId = duplicateProjectById(summary.id);
    if (!copyId) {
      setNotice("Storage full — couldn't duplicate project.");
      return;
    }
    setProjects(listProjects());
    setNotice(`Duplicated as “${summary.name} copy”.`);
  };

  const [pendingDeleteId, setPendingDeleteId] = useState<string | null>(null);

  const handleDeleteProject = (summary: ProjectSummary) => {
    if (summary.id === meta.id) {
      setNotice('Cannot delete the currently open project from settings.');
      return;
    }
    if (pendingDeleteId !== summary.id) {
      setPendingDeleteId(summary.id);
      setNotice(`Click Delete again to permanently remove “${summary.name}”.`);
      return;
    }
    setPendingDeleteId(null);
    deleteProjectById(summary.id);
    setProjects(listProjects());
    setUsageBytes(estimateUsageBytes());
    setNotice(`Deleted “${summary.name}”.`);
  };

  return (
    <div
      className="dialog-backdrop"
      role="presentation"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        ref={dialogRef}
        className="dialog dialog--wide project-settings-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby={`${baseId}-title`}
      >
        <div className="dialog__header">
          <div className="project-settings-dialog__header-text">
            <span className="project-settings-dialog__badge" aria-hidden="true">
              <SettingsIcon size={16} />
            </span>
            <div>
              <h2 id={`${baseId}-title`}>Project Settings</h2>
              <span className="dialog__subtitle">
                Store details, currency formatting, custom variables &amp; storage
              </span>
            </div>
          </div>
          <button
            type="button"
            className="dialog__close"
            onClick={onClose}
            aria-label="Close dialog"
            tabIndex={0}
            {...tooltipProps('Close', 'esc')}
          >
            <XIcon size={18} aria-hidden="true" />
          </button>
        </div>

        {/* Tab navigation */}
        <div className="project-settings-dialog__tabs" role="tablist">
          <button
            tabIndex={0}
            type="button"
            role="tab"
            aria-selected={tab === 'general'}
            className={tab === 'general' ? 'is-active' : ''}
            onClick={() => setTab('general')}
          >
            <StoreIcon size={14} aria-hidden="true" />
            General &amp; Pricing
          </button>
          <button
            tabIndex={0}
            type="button"
            role="tab"
            aria-selected={tab === 'variables'}
            className={tab === 'variables' ? 'is-active' : ''}
            onClick={() => setTab('variables')}
          >
            <VariableIcon size={14} aria-hidden="true" />
            Dynamic Variables
          </button>
          <button
            tabIndex={0}
            type="button"
            role="tab"
            aria-selected={tab === 'storage'}
            className={tab === 'storage' ? 'is-active' : ''}
            onClick={() => setTab('storage')}
          >
            <HardDriveIcon size={14} aria-hidden="true" />
            Storage &amp; Backups
          </button>
          <button
            tabIndex={0}
            type="button"
            role="tab"
            aria-selected={tab === 'shortcuts'}
            className={tab === 'shortcuts' ? 'is-active' : ''}
            onClick={() => setTab('shortcuts')}
          >
            <KeyboardIcon size={14} aria-hidden="true" />
            Shortcuts
          </button>
        </div>

        <div className="dialog__body project-settings-dialog__body">
          {tab === 'general' ? (
            <div className="project-settings-dialog__grid">
              <fieldset className="product-form__group">
                <legend>Project &amp; Store Information</legend>
                <label className="field">
                  <span>Project Name</span>
                  <input
                    ref={nameInputRef}
                    type="text"
                    value={meta.name}
                    onChange={(e) => renameProject(e.target.value)}
                  />
                </label>

                <label className="field">
                  <span>Store Name (printed on badges/tags)</span>
                  <input
                    type="text"
                    placeholder="e.g. Metro Supermarket"
                    value={settings.storeName ?? ''}
                    onChange={(e) =>
                      setSettings({
                        storeName: e.target.value || undefined,
                      })
                    }
                  />
                </label>

                <label className="field">
                  <span>Currency</span>
                  <select
                    value={settings.currency}
                    onChange={(e) =>
                      setSettings({
                        currency: e.target.value as CurrencyCode,
                      })
                    }
                  >
                    {CURRENCY_OPTIONS.map((code) => {
                      const info = CURRENCIES[code];
                      return (
                        <option key={code} value={code}>
                          {code} ({info.symbol}) — {info.name}
                        </option>
                      );
                    })}
                  </select>
                </label>

                <label className="field">
                  <span>Formatting Locale</span>
                  <select
                    value={settings.locale}
                    onChange={(e) =>
                      setSettings({
                        locale: e.target.value,
                      })
                    }
                  >
                    {LOCALE_OPTIONS.map((loc) => (
                      <option key={loc.id} value={loc.id}>
                        {loc.name} ({loc.id})
                      </option>
                    ))}
                  </select>
                </label>
              </fieldset>

              <fieldset className="product-form__group">
                <legend>Pricing &amp; Tax Rules</legend>
                <label className="field">
                  <span>Charm Pricing Ending</span>
                  <select
                    value={settings.charmEnding}
                    onChange={(e) =>
                      setSettings({
                        charmEnding: e.target.value as ProjectSettings['charmEnding'],
                      })
                    }
                  >
                    {CHARM_OPTIONS.map((opt) => (
                      <option key={opt.value} value={opt.value}>
                        {opt.label}
                      </option>
                    ))}
                  </select>
                  <small className="field-hint">
                    Automatically rounds price endings for psychological retail pricing.
                  </small>
                </label>

                <label className="field">
                  <span>Default VAT / Sales Tax Rate</span>
                  <div className="project-settings-dialog__vat-input">
                    <input
                      type="number"
                      min={0}
                      max={100}
                      step={0.5}
                      value={settings.vatRate ?? 0}
                      onChange={(e) => {
                        const val = Number(e.target.value);
                        setSettings({
                          vatRate: Number.isFinite(val) ? Math.max(0, val) : undefined,
                        });
                      }}
                    />
                    <span className="project-settings-dialog__unit">%</span>
                  </div>
                  <div className="project-settings-dialog__chips">
                    {Object.entries(SUGGESTED_VAT_RATES).map(([code, percent]) => {
                      return (
                        <button
                          tabIndex={0}
                          key={code}
                          type="button"
                          className={`lp-chip${settings.vatRate === percent ? ' is-active' : ''}`}
                          onClick={() => setSettings({ vatRate: percent })}
                        >
                          {percent}% ({code})
                        </button>
                      );
                    })}
                  </div>
                </label>

                <label className="field">
                  <span>Unit Price Standard Basis</span>
                  <select
                    value={settings.unitPriceBasis}
                    onChange={(e) =>
                      setSettings({
                        unitPriceBasis: e.target.value as ProjectSettings['unitPriceBasis'],
                      })
                    }
                  >
                    {BASIS_OPTIONS.map((opt) => (
                      <option key={opt.value} value={opt.value}>
                        {opt.label}
                      </option>
                    ))}
                  </select>
                </label>
              </fieldset>
            </div>
          ) : null}

          {tab === 'variables' ? (
            <div className="project-settings-dialog__variables">
              <ProjectVariablesSection />
            </div>
          ) : null}

          {tab === 'storage' ? (
            <div className="project-settings-dialog__storage">
              <div className="project-settings-dialog__meter-card">
                <div className="project-settings-dialog__meter-head">
                  <strong>Browser Storage Quota</strong>
                  <span>{storageNote(storageLevel(usageBytes, STORAGE_BUDGET_BYTES))}</span>
                </div>
                <div
                  className="project-settings-dialog__bar"
                  role="progressbar"
                  aria-valuenow={usagePercent}
                  aria-valuemin={0}
                  aria-valuemax={100}
                >
                  <div
                    className="project-settings-dialog__bar-fill"
                    style={{ width: `${usagePercent}%` }}
                  />
                </div>
                <div className="project-settings-dialog__backup-action">
                  <button
                    tabIndex={0}
                    type="button"
                    className="button button--small"
                    onClick={() => {
                      downloadProjectBackup();
                      setNotice('Project backup downloaded.');
                    }}
                  >
                    <DownloadIcon size={14} aria-hidden="true" />
                    Download JSON Backup
                  </button>
                </div>
              </div>

              {notice ? (
                <div className="lp-note lp-note--neutral" role="status">
                  {notice}
                </div>
              ) : null}

              <div className="project-settings-dialog__projects-list">
                <h3>Projects in this browser</h3>
                <ul className="project-settings-dialog__rows">
                  {projects.map((p) => {
                    const isCurrent = p.id === meta.id;
                    return (
                      <li key={p.id} className="project-settings-dialog__row">
                        <div className="project-settings-dialog__row-info">
                          <strong className="project-settings-dialog__row-name">
                            {p.name}
                            {isCurrent ? (
                              <span className="lp-chip lp-chip--blue">Active</span>
                            ) : null}
                          </strong>
                          <span className="project-settings-dialog__row-meta">
                            {p.labelCount} labels · {p.productCount} products
                          </span>
                        </div>
                        <div className="project-settings-dialog__row-actions">
                          <button
                            tabIndex={0}
                            type="button"
                            className="button button--small button--subtle"
                            title="Duplicate this project"
                            onClick={() => handleDuplicateProject(p)}
                          >
                            <CopyIcon size={13} aria-hidden="true" />
                            Duplicate
                          </button>
                          {!isCurrent ? (
                            <button
                              tabIndex={0}
                              type="button"
                              className="button button--small button--danger"
                              title="Delete project"
                              onClick={() => handleDeleteProject(p)}
                            >
                              <Trash2Icon size={13} aria-hidden="true" />
                              Delete
                            </button>
                          ) : null}
                        </div>
                      </li>
                    );
                  })}
                </ul>
              </div>
            </div>
          ) : null}

          {tab === 'shortcuts' ? (
            <div className="project-settings-dialog__shortcuts">
              <div className="project-settings-dialog__shortcuts-grid">
                {SHORTCUT_GROUPS.map((group) => (
                  <div key={group.name} className="project-settings-dialog__shortcut-group">
                    <h4>{group.name}</h4>
                    <table className="project-settings-dialog__shortcut-table">
                      <tbody>
                        {group.entries.map((sc) => (
                          <tr key={sc.label}>
                            <td>{sc.label}</td>
                            <td className="project-settings-dialog__keys">
                              {sc.keys.map((key) => (
                                <kbd key={key}>{formatShortcut(key, PLATFORM)}</kbd>
                              ))}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                ))}
              </div>
            </div>
          ) : null}
        </div>

        <div className="dialog__footer">
          <button tabIndex={0} type="button" className="button button--primary" onClick={onClose}>
            Done
          </button>
        </div>
      </div>
    </div>
  );
}
