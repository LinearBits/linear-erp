import { useEffect, useId, useRef, useState, type DragEvent } from 'react';
import {
  AlertTriangleIcon,
  CheckIcon,
  ChevronDownIcon,
  ImageIcon as ImageIcon,
  ImagePlusIcon,
  PaletteIcon,
  RotateCcwIcon,
  SparklesIcon,
  Trash2Icon,
  UploadIcon,
} from 'lucide-react';
import { formatDecimal } from '@erp/kit/format';
import type { LabelNodeShape } from '../../types';
import {
  DEFAULT_BRAND_PALETTE,
  applyBrandPalette,
  customBrandPalette,
  type BrandPalette,
} from '../../lib/brandKit';
import { createElement } from '../../lib/elementFactory';
import { importImageFile } from '../../lib/imageImport';
import { useProjectStore } from '../../store/projectStore';
import { tooltipProps } from '../app/useTooltip';
import { ColorField } from '../inspector/controls';
import {
  blurOnEnter,
  dragHasFiles,
  LOGO_IMPORT,
  paletteChecks,
  PHOTO_ACCEPT,
  photoFileProblem,
  type ContrastGrade,
} from './designPanelModel';
import { Note } from './Note';
import './designPanel.css';
import type { JSX } from 'react';

const PALETTE_FIELDS: ReadonlyArray<{
  id: keyof BrandPalette;
  label: string;
}> = [
  { id: 'primary', label: 'Primary' },
  { id: 'secondary', label: 'Ink' },
  { id: 'accent', label: 'Offer' },
];

import { createRuntimeToken } from '@/lib/runtime/appRuntimeTypes';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { accountLocalKey, readAccountLocalItem } from '@/lib/persistence/moduleState';

const OPEN_STORAGE_KEY = 'lb.erp.price-tags.brand-kit-open:v1';

function loadOpen(): boolean {
  try {
    if (typeof window === 'undefined') return false;
    return readAccountLocalItem(window.localStorage, OPEN_STORAGE_KEY) === '1';
  } catch {
    return false;
  }
}

function saveOpen(open: boolean): void {
  try {
    window.localStorage.setItem(accountLocalKey(OPEN_STORAGE_KEY), open ? '1' : '0');
  } catch {
    // Storage can be blocked; the panel simply is not remembered open.
  }
}

/**
 * The request the panel last acted on. The Create tab remounts the panel with
 * the same request each time it is shown again, which must not replay it.
 */
const ANSWERED_OPEN_REQUEST_TOKEN = createRuntimeToken<{ last: number }>(
  'erp:price-tags:brand-kit-open-request',
);

function gradeTone(grade: ContrastGrade): 'green' | 'amber' | 'red' {
  if (grade === 'AAA' || grade === 'AA') return 'green';
  return grade === 'AA Large' ? 'amber' : 'red';
}

export function BrandKitPanel({
  target,
  openRequest,
}: {
  target: LabelNodeShape | null;
  /** A new value expands the panel, scrolls it into view and focuses it. */
  openRequest?: number | undefined;
}): JSX.Element {
  const runtime = useAppRuntime();
  const baseId = useId();
  const settings = useProjectStore((state) => state.settings);
  const setSettings = useProjectStore((state) => state.setSettings);
  const updateLabel = useProjectStore((state) => state.updateLabel);
  const setEditingLabel = useProjectStore((state) => state.setEditingLabel);
  const setSelectedElements = useProjectStore((state) => state.setSelectedElements);
  const [open, setOpen] = useState(loadOpen);
  const [storeDraft, setStoreDraft] = useState(settings.storeName ?? '');
  const [working, setWorking] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [flash, setFlash] = useState<string | null>(null);
  const [logoDrag, setLogoDrag] = useState(false);
  const logoInput = useRef<HTMLInputElement>(null);
  const detailsRef = useRef<HTMLDetailsElement>(null);

  useEffect(() => {
    const answered = runtime.get(ANSWERED_OPEN_REQUEST_TOKEN, (rt) => {
      const state = { last: 0 };
      rt.onAccountReset(() => {
        state.last = 0;
      });
      return state;
    });
    if (!openRequest || openRequest === answered.last) return;
    setOpen(true);
    saveOpen(true);
    const frame = window.requestAnimationFrame(() => {
      answered.last = openRequest;
      const details = detailsRef.current;
      details?.scrollIntoView({ block: 'start' });
      details?.querySelector('summary')?.focus({ preventScroll: true });
    });
    return () => window.cancelAnimationFrame(frame);
  }, [openRequest]);

  useEffect(() => setStoreDraft(settings.storeName ?? ''), [settings.storeName]);

  useEffect(() => {
    if (flash === null) return;
    const timer = window.setTimeout(() => setFlash(null), 2200);
    return () => window.clearTimeout(timer);
  }, [flash]);

  const palette = settings.brandColors ?? DEFAULT_BRAND_PALETTE;
  const checks = paletteChecks(palette);
  const hasLowContrast = checks.some((check) => gradeTone(check.grade) !== 'green');
  const isDefaultPalette = customBrandPalette(palette) === null;
  const targetNote =
    flash ?? (target ? `Applies to ${target.data.name}` : 'Select a design to apply the kit');

  const updatePalette = (id: keyof BrandPalette, value: string) => {
    setSettings({ brandColors: { ...palette, [id]: value } });
  };

  const uploadLogo = async (file: File | undefined) => {
    if (!file) return;
    const problem = photoFileProblem(file, 'logo');
    if (problem) {
      setError(problem);
      return;
    }
    setWorking(true);
    try {
      const imported = await importImageFile(file, LOGO_IMPORT);
      setSettings({ storeLogo: imported.src });
      setError(null);
    } catch (uploadError) {
      setError(uploadError instanceof Error ? uploadError.message : 'Could not import that logo.');
    } finally {
      setWorking(false);
    }
  };

  const insertLogo = () => {
    if (!target || !settings.storeLogo) return;
    const existing = target.data.elements.find(
      (element) => element.type === 'image' && element.name === 'Store logo',
    );
    if (existing?.type === 'image') {
      updateLabel(target.id, {
        elements: target.data.elements.map((element) =>
          element.id === existing.id ? { ...existing, src: settings.storeLogo ?? '' } : element,
        ),
      });
      setEditingLabel(target.id);
      setSelectedElements([existing.id]);
      setFlash(`Logo updated on ${target.data.name}`);
      return;
    }
    const element = createElement('image', {
      labelWidthMm: target.data.size.widthMm,
      labelHeightMm: target.data.size.heightMm,
    });
    if (element.type !== 'image') return;
    element.name = 'Store logo';
    element.src = settings.storeLogo;
    element.fit = 'contain';
    element.frame = {
      xMm: target.data.size.widthMm * 0.05,
      yMm: target.data.size.heightMm * 0.04,
      wMm: Math.min(52, target.data.size.widthMm * 0.28),
      hMm: Math.min(26, target.data.size.heightMm * 0.1),
    };
    updateLabel(target.id, {
      elements: [...target.data.elements, element],
    });
    setEditingLabel(target.id);
    setSelectedElements([element.id]);
    setFlash(`Logo added to ${target.data.name}`);
  };

  const applyPalette = () => {
    if (!target) return;
    updateLabel(target.id, applyBrandPalette(target.data, palette));
    setEditingLabel(target.id);
    setFlash(`Colours applied to ${target.data.name}`);
  };

  const logoDragEvents = {
    onDragOver: (event: DragEvent<HTMLDivElement>) => {
      if (!dragHasFiles([...event.dataTransfer.types])) return;
      event.preventDefault();
      event.dataTransfer.dropEffect = 'copy';
      setLogoDrag(true);
    },
    onDragLeave: (event: DragEvent<HTMLDivElement>) => {
      if (event.currentTarget.contains(event.relatedTarget as Node | null)) return;
      setLogoDrag(false);
    },
    onDrop: (event: DragEvent<HTMLDivElement>) => {
      if (!dragHasFiles([...event.dataTransfer.types])) return;
      event.preventDefault();
      event.stopPropagation();
      setLogoDrag(false);
      void uploadLogo(event.dataTransfer.files[0]);
    },
  };

  return (
    <details
      ref={detailsRef}
      className="brand-kit"
      open={open}
      onToggle={(event) => {
        const next = event.currentTarget.open;
        setOpen(next);
        saveOpen(next);
      }}
    >
      <summary className="brand-kit__summary">
        <span className="brand-kit__title">
          <span className="brand-kit__title-icon" aria-hidden="true">
            <PaletteIcon size={15} />
          </span>
          <span>
            <strong>Brand kit</strong>
            <small>Logo, name and colours</small>
          </span>
        </span>
        <span className="brand-kit__stack" aria-hidden="true">
          {PALETTE_FIELDS.map((field) => (
            <i key={field.id} style={{ background: palette[field.id] }} />
          ))}
        </span>
        <ChevronDownIcon className="brand-kit__chevron" size={15} aria-hidden="true" />
      </summary>
      <div className="brand-kit__body">
        <label className="design-panel__field">
          <span>Store name</span>
          <input
            value={storeDraft}
            placeholder="e.g. Nile Market"
            onChange={(event) => setStoreDraft(event.target.value)}
            onKeyDown={blurOnEnter}
            onBlur={() => {
              if (storeDraft !== (settings.storeName ?? '')) {
                setSettings({ storeName: storeDraft });
              }
            }}
          />
        </label>

        <div className={`brand-kit__logo${logoDrag ? ' is-over' : ''}`} {...logoDragEvents}>
          <span className="brand-kit__logo-tile">
            {settings.storeLogo ? (
              <img src={settings.storeLogo} alt="Store logo" />
            ) : (
              <ImageIcon size={16} aria-hidden="true" />
            )}
          </span>
          <span className="brand-kit__logo-copy">
            <strong>
              {logoDrag ? 'Drop to use as logo' : settings.storeLogo ? 'Store logo' : 'No logo yet'}
            </strong>
            <small>Transparent PNG</small>
          </span>
          <button
            tabIndex={working ? -1 : 0}
            type="button"
            className="button button--small"
            onClick={() => logoInput.current?.click()}
            disabled={working}
            aria-busy={working}
            aria-label={
              working ? 'Optimising logo' : settings.storeLogo ? 'Replace logo' : 'Upload logo'
            }
          >
            <UploadIcon size={13} aria-hidden="true" />
            {working ? 'Optimising…' : settings.storeLogo ? 'Replace' : 'Upload'}
          </button>
          {settings.storeLogo ? (
            <button
              type="button"
              className="brand-kit__icon-button"
              aria-label="Remove store logo"
              tabIndex={0}
              {...tooltipProps('Remove store logo')}
              onClick={() => setSettings({ storeLogo: undefined })}
            >
              <Trash2Icon size={13} />
            </button>
          ) : null}
        </div>

        <div className="brand-kit__palette" role="group" aria-labelledby={`${baseId}-palette`}>
          <div className="brand-kit__palette-head">
            <span id={`${baseId}-palette`}>Campaign colours</span>
            {isDefaultPalette ? null : (
              <button
                tabIndex={0}
                type="button"
                className="brand-kit__reset"
                onClick={() => setSettings({ brandColors: { ...DEFAULT_BRAND_PALETTE } })}
              >
                <RotateCcwIcon size={11} aria-hidden="true" />
                Reset
              </button>
            )}
          </div>
          <div className="brand-kit__swatches">
            {PALETTE_FIELDS.map((field) => (
              <ColorField
                key={field.id}
                label={field.label}
                value={palette[field.id]}
                swatches={false}
                onChange={(value) => updatePalette(field.id, value)}
              />
            ))}
          </div>
        </div>

        <ul className="brand-kit__checks" aria-label="Contrast checks">
          {checks.map((check) => {
            const tone = gradeTone(check.grade);
            return (
              <li key={check.id}>
                <span
                  className="brand-kit__sample"
                  style={{
                    color: check.foreground,
                    background: check.background,
                  }}
                  aria-hidden="true"
                >
                  Aa
                </span>
                <span className="brand-kit__check-label">{check.label}</span>
                <span className="brand-kit__ratio">{formatDecimal(check.ratio, 1)}:1</span>
                <span className={`lp-chip lp-chip--${tone}`}>
                  {tone === 'green' ? (
                    <CheckIcon size={10} strokeWidth={3} aria-hidden="true" />
                  ) : (
                    <AlertTriangleIcon size={10} aria-hidden="true" />
                  )}
                  {check.grade}
                </span>
              </li>
            );
          })}
        </ul>
        {hasLowContrast ? (
          <p className="brand-kit__advice">
            Low-contrast pairs are hard to read from the aisle — darken the fill or lighten the
            copy.
          </p>
        ) : null}

        <div className="brand-kit__actions">
          <button
            tabIndex={!target || !settings.storeLogo ? -1 : 0}
            type="button"
            className="button button--small"
            disabled={!target || !settings.storeLogo}
            title={
              !settings.storeLogo
                ? 'Upload a logo first'
                : !target
                  ? 'Select a design first'
                  : undefined
            }
            onClick={insertLogo}
          >
            <ImagePlusIcon size={13} aria-hidden="true" /> Insert logo
          </button>
          <button
            tabIndex={!target ? -1 : 0}
            type="button"
            className="button button--small button--primary"
            disabled={!target}
            title={target ? undefined : 'Select a design first'}
            onClick={applyPalette}
          >
            <SparklesIcon size={13} aria-hidden="true" /> Apply colours
          </button>
        </div>
        <p className="brand-kit__target" role="status" title={targetNote}>
          {flash ? <CheckIcon size={12} aria-hidden="true" /> : null}
          <span>{targetNote}</span>
        </p>
        <input
          ref={logoInput}
          type="file"
          accept={PHOTO_ACCEPT}
          hidden
          onChange={(event) => {
            void uploadLogo(event.target.files?.[0]);
            event.target.value = '';
          }}
        />
        {error ? (
          <Note tone="error" onDismiss={() => setError(null)}>
            {error}
          </Note>
        ) : null}
      </div>
    </details>
  );
}
