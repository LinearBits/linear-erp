import { useEffect, useMemo, useRef, useState } from 'react';
import type { KeyboardEvent, MouseEvent } from 'react';
import {
  BarcodeIcon,
  CircleCheckIcon,
  CircleDollarSignIcon,
  CloudOffIcon,
  DownloadIcon,
  ImageIcon as ImageIcon,
  LayoutTemplateIcon,
  LoaderCircleIcon,
  Maximize2Icon,
  Minimize2Icon,
  MinusIcon,
  PanelLeftIcon,
  QrCodeIcon,
  Redo2Icon,
  SearchIcon,
  SettingsIcon,
  ShapesIcon,
  ShieldCheckIcon,
  SlidersHorizontalIcon,
  SparklesIcon,
  TagIcon,
  TypeIcon,
  Undo2Icon,
} from 'lucide-react';
import { formatTime } from '@erp/kit/format';
import type { ElementType } from '../../types';
import { createElement } from '../../lib/elementFactory';
import { importImageFile } from '../../lib/imageImport';
import { useProjectStore } from '../../store/projectStore';
import { routeHref } from '../app/appNavigation';
import { tooltipGroupProps, tooltipProps } from '../app/useTooltip';
import { SAVE_SETTLE_MS, saveStatusCopy, type SaveState } from './editorChrome';

interface ToolbarProps {
  view: 'design' | 'sheet';
  onViewChange(view: 'design' | 'sheet'): void;
  onOpenExport(): void;
  onOpenTemplates(): void;
  onOpenCommand(): void;
  onOpenPreflight(): void;
  onOpenSettings?: (() => void) | undefined;
  onGoHome(): void;
  focusMode: boolean;
  onToggleFocus(): void;
  mobilePanel: 'create' | 'properties' | null;
  onToggleMobilePanel(panel: 'create' | 'properties'): void;
}

const ELEMENT_BUTTONS: Array<{
  type: ElementType | 'starburst';
  title: string;
  icon: typeof TypeIcon;
}> = [
  { type: 'text', title: 'Add text', icon: TypeIcon },
  { type: 'price', title: 'Add price', icon: CircleDollarSignIcon },
  { type: 'barcode', title: 'Add barcode', icon: BarcodeIcon },
  { type: 'qrcode', title: 'Add QR code', icon: QrCodeIcon },
  { type: 'image', title: 'Add image', icon: ImageIcon },
  { type: 'shape', title: 'Add shape', icon: ShapesIcon },
  { type: 'starburst', title: 'Add starburst', icon: SparklesIcon },
  { type: 'line', title: 'Add divider line', icon: MinusIcon },
];

function useSaveState(): { state: SaveState; savedAt: number | null } {
  const dirty = useProjectStore((state) => state.dirty);
  const saveFailed = useProjectStore((state) => state.saveFailed);
  const savePaused = useProjectStore((state) => state.savePaused);
  const [pending, setPending] = useState(false);
  const [savedAt, setSavedAt] = useState<number | null>(null);
  const lastDirty = useRef(dirty);
  const paused = useRef(savePaused);

  useEffect(() => {
    // Settling the clash leaves this tab in step with storage from now on.
    if (paused.current && !savePaused) setSavedAt(Date.now());
    paused.current = savePaused;
  }, [savePaused]);

  useEffect(() => {
    if (lastDirty.current === dirty) return;
    lastDirty.current = dirty;
    setPending(true);
    const timer = window.setTimeout(() => {
      setPending(false);
      // Edits made while saving is paused were not written.
      if (!paused.current) setSavedAt(Date.now());
    }, SAVE_SETTLE_MS);
    return () => window.clearTimeout(timer);
  }, [dirty]);

  return {
    // Paused first: nothing is written, whatever the last attempt did.
    state: savePaused ? 'paused' : saveFailed ? 'failed' : pending ? 'saving' : 'saved',
    savedAt,
  };
}

export function Toolbar({
  view,
  onViewChange,
  onOpenExport,
  onOpenTemplates,
  onOpenCommand,
  onOpenPreflight,
  onOpenSettings,
  onGoHome,
  focusMode,
  onToggleFocus,
  mobilePanel,
  onToggleMobilePanel,
}: ToolbarProps) {
  const name = useProjectStore((state) => state.meta.name);
  const renameProject = useProjectStore((state) => state.renameProject);
  const canUndo = useProjectStore((state) => state.past.length > 0);
  const canRedo = useProjectStore((state) => state.future.length > 0);
  const undo = useProjectStore((state) => state.undo);
  const redo = useProjectStore((state) => state.redo);
  const editingLabelId = useProjectStore((state) => state.editingLabelId);
  const addElement = useProjectStore((state) => state.addElement);
  const nodes = useProjectStore((state) => state.nodes);
  const selectedNodeIds = useMemo(
    () => nodes.filter((node) => node.selected).map((node) => node.id),
    [nodes],
  );

  const [imageError, setImageError] = useState<string | null>(null);
  const fileInput = useRef<HTMLInputElement>(null);
  const pendingImageLabel = useRef<string | null>(null);
  const nameAtFocus = useRef(name);
  const save = useSaveState();
  const saveCopy = saveStatusCopy(save.state, save.savedAt ? formatTime(save.savedAt) : null);

  const targetLabelId =
    editingLabelId ?? (selectedNodeIds.length === 1 ? selectedNodeIds[0] : null);
  const targetLabel = nodes.find((node) => node.id === targetLabelId);

  const handleAdd = (type: ElementType | 'starburst') => {
    if (!targetLabelId || !targetLabel) return;
    if (type === 'image') {
      pendingImageLabel.current = targetLabelId;
      fileInput.current?.click();
      return;
    }
    const element = createElement(type === 'starburst' ? 'shape' : type, {
      labelWidthMm: targetLabel.data.size.widthMm,
      labelHeightMm: targetLabel.data.size.heightMm,
      shape: type === 'starburst' ? 'starburst' : undefined,
    });
    addElement(targetLabelId, element);
  };

  const handleImageFile = async (file: File | undefined) => {
    const labelId = pendingImageLabel.current;
    pendingImageLabel.current = null;
    if (!file || !labelId) return;
    const label = useProjectStore.getState().nodes.find((node) => node.id === labelId);
    if (!label) return;
    try {
      const imported = await importImageFile(file);
      const element = createElement('image', {
        labelWidthMm: label.data.size.widthMm,
        labelHeightMm: label.data.size.heightMm,
      });
      if (element.type === 'image') element.src = imported.src;
      addElement(labelId, element);
      setImageError(null);
    } catch (error) {
      setImageError(error instanceof Error ? error.message : 'Could not read that image.');
    }
  };

  const handleViewKeyDown = (event: KeyboardEvent<HTMLButtonElement>) => {
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
    event.preventDefault();
    const next = view === 'design' ? 'sheet' : 'design';
    onViewChange(next);
    const sibling = event.currentTarget.parentElement?.querySelector<HTMLButtonElement>(
      `[data-view="${next}"]`,
    );
    sibling?.focus();
  };

  const handleHome = (event: MouseEvent<HTMLAnchorElement>) => {
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
      return;
    }
    event.preventDefault();
    onGoHome();
  };

  const handleNameKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Enter') {
      event.currentTarget.blur();
    } else if (event.key === 'Escape') {
      event.stopPropagation();
      renameProject(nameAtFocus.current);
      event.currentTarget.blur();
    }
  };

  const SaveIcon =
    save.state === 'saving'
      ? LoaderCircleIcon
      : save.state === 'failed' || save.state === 'paused'
        ? CloudOffIcon
        : CircleCheckIcon;

  return (
    <header className="toolbar" {...tooltipGroupProps}>
      <div className="toolbar__group toolbar__group--brand">
        <a
          className="toolbar__home"
          href={routeHref('home')}
          onClick={handleHome}
          aria-label="PriceTag Studio dashboard"
          {...tooltipProps('Dashboard')}
        >
          <span className="toolbar__mark" aria-hidden="true">
            <TagIcon size={15} strokeWidth={2.25} />
          </span>
          <span className="toolbar__logo" aria-hidden="true">
            PriceTag <em>Studio</em>
          </span>
        </a>
        <span className="toolbar__crumb" aria-hidden="true">
          /
        </span>
        <input
          className="toolbar__name"
          dir="auto"
          value={name}
          onChange={(event) => renameProject(event.target.value)}
          onFocus={(event) => {
            nameAtFocus.current = name;
            event.currentTarget.select();
          }}
          onBlur={() => {
            if (!name.trim()) renameProject(nameAtFocus.current || 'Untitled');
          }}
          onKeyDown={handleNameKeyDown}
          aria-label="Project name"
          spellCheck={false}
          maxLength={120}
          // Narrow toolbars cut the name short, so the tooltip carries it.
          {...tooltipProps(name.trim() ? `Rename “${name}”` : 'Rename project')}
        />
        <span
          className="toolbar__save-status"
          data-state={save.state}
          {...tooltipProps(saveCopy.detail)}
        >
          <SaveIcon size={14} aria-hidden="true" />
          <span className="toolbar__save-label" aria-hidden="true">
            {saveCopy.label}
          </span>
          {/* Narrow toolbars hide the label, so screen readers get this copy. */}
          <span className="sr-only">{saveCopy.label}</span>
        </span>
        {onOpenSettings ? (
          <button
            type="button"
            className="toolbar__button toolbar__button--settings"
            onClick={onOpenSettings}
            aria-label="Open project settings"
            tabIndex={0}
            {...tooltipProps('Project settings & variables')}
          >
            <SettingsIcon size={15} />
          </button>
        ) : null}
        <span className="sr-only" role="status" aria-live="polite">
          {save.state === 'failed' ? saveCopy.detail : ''}
        </span>
      </div>

      <span className="toolbar__sep" aria-hidden="true" />

      <div className="toolbar__group toolbar__group--history" role="group" aria-label="History">
        <button
          type="button"
          className="toolbar__button"
          onClick={undo}
          disabled={!canUndo}
          aria-label="Undo"
          tabIndex={!canUndo ? -1 : 0}
          {...tooltipProps('Undo', 'mod+z')}
        >
          <Undo2Icon size={16} />
        </button>
        <button
          type="button"
          className="toolbar__button"
          onClick={redo}
          disabled={!canRedo}
          aria-label="Redo"
          tabIndex={!canRedo ? -1 : 0}
          {...tooltipProps('Redo', 'mod+shift+z')}
        >
          <Redo2Icon size={16} />
        </button>
      </div>

      <span className="toolbar__sep" aria-hidden="true" />

      <div
        className="toolbar__group toolbar__group--elements"
        role="group"
        aria-label="Insert element"
        data-disabled={!targetLabelId}
      >
        {ELEMENT_BUTTONS.map(({ type, title, icon: Icon }) => (
          <button
            type="button"
            key={type}
            className="toolbar__button"
            onClick={() => handleAdd(type)}
            aria-disabled={!targetLabelId}
            aria-label={targetLabelId ? title : `${title} (select a design first)`}
            tabIndex={0}
            {...tooltipProps(targetLabelId ? title : `${title} — select a design first`)}
          >
            <Icon size={16} />
          </button>
        ))}
        <input
          ref={fileInput}
          type="file"
          accept="image/*"
          hidden
          onChange={(event) => {
            void handleImageFile(event.target.files?.[0]);
            event.target.value = '';
          }}
        />
      </div>

      <div className="toolbar__spacer" />

      {imageError ? (
        <span className="toolbar__error" role="alert">
          {imageError}
        </span>
      ) : null}

      <div className="toolbar__group toolbar__group--mobile" role="group" aria-label="Side panels">
        <button
          type="button"
          className={`toolbar__button${mobilePanel === 'create' ? ' is-active' : ''}`}
          onClick={() => onToggleMobilePanel('create')}
          aria-label="Open create panel"
          aria-pressed={mobilePanel === 'create'}
          tabIndex={0}
          {...tooltipProps('Create panel')}
        >
          <PanelLeftIcon size={16} />
        </button>
        <button
          type="button"
          className={`toolbar__button${mobilePanel === 'properties' ? ' is-active' : ''}`}
          onClick={() => onToggleMobilePanel('properties')}
          aria-label="Open properties panel"
          aria-pressed={mobilePanel === 'properties'}
          tabIndex={0}
          {...tooltipProps('Properties panel')}
        >
          <SlidersHorizontalIcon size={16} />
        </button>
      </div>

      <div className="toolbar__group toolbar__group--view">
        <div className="toolbar__toggle" role="tablist" aria-label="View">
          <button
            type="button"
            role="tab"
            data-view="design"
            aria-selected={view === 'design'}
            className={view === 'design' ? 'is-active' : ''}
            onClick={() => onViewChange('design')}
            onKeyDown={handleViewKeyDown}
            tabIndex={view === 'design' ? 0 : -1}
          >
            Design
          </button>
          <button
            type="button"
            role="tab"
            data-view="sheet"
            aria-label="Print sheet"
            aria-selected={view === 'sheet'}
            className={view === 'sheet' ? 'is-active' : ''}
            onClick={() => onViewChange('sheet')}
            onKeyDown={handleViewKeyDown}
            tabIndex={view === 'sheet' ? 0 : -1}
          >
            <span className="toolbar__view-label">Print sheet</span>
            <span className="toolbar__view-label--compact" aria-hidden="true">
              Print
            </span>
          </button>
        </div>
      </div>

      <span className="toolbar__sep" aria-hidden="true" />

      <div className="toolbar__group toolbar__group--actions">
        <button
          type="button"
          className="toolbar__button toolbar__button--command"
          onClick={onOpenCommand}
          aria-label="Open quick actions"
          tabIndex={0}
          {...tooltipProps('Quick actions', 'mod+k')}
        >
          <SearchIcon size={16} />
        </button>
        <button
          type="button"
          className="toolbar__button toolbar__button--preflight"
          onClick={onOpenPreflight}
          aria-label="Run campaign preflight"
          tabIndex={0}
          {...tooltipProps('Campaign preflight')}
        >
          <ShieldCheckIcon size={16} />
        </button>
        <button
          type="button"
          className={`toolbar__button toolbar__button--focus${focusMode ? ' is-active' : ''}`}
          onClick={onToggleFocus}
          aria-label={focusMode ? 'Exit focus mode' : 'Enter focus mode'}
          aria-pressed={focusMode}
          tabIndex={0}
          {...tooltipProps(focusMode ? 'Exit focus mode' : 'Focus mode', 'f')}
        >
          {focusMode ? <Minimize2Icon size={16} /> : <Maximize2Icon size={16} />}
        </button>
      </div>

      <span className="toolbar__sep" aria-hidden="true" />

      <div className="toolbar__group toolbar__group--actions toolbar__group--primary">
        <button
          type="button"
          className="toolbar__button toolbar__button--labelled toolbar__button--templates"
          onClick={onOpenTemplates}
          aria-label="Browse templates"
          tabIndex={0}
          {...tooltipProps('Browse templates')}
        >
          <LayoutTemplateIcon size={16} />
          <span>Templates</span>
        </button>
        <button
          type="button"
          className="toolbar__button toolbar__button--primary"
          onClick={onOpenExport}
          aria-label="Export design"
          tabIndex={0}
          {...tooltipProps('PDF, PNG, JPEG, WebP, SVG or ZIP')}
        >
          <DownloadIcon size={16} />
          <span>Export</span>
        </button>
      </div>
    </header>
  );
}
