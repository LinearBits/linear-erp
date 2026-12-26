import { ClipboardCopyIcon } from 'lucide-react';
import type { LabelNodeShape, ProjectSettings, Product } from '../../lib/types';
import { effectiveTransparent } from '../../lib/rasterFormat';
import {
  canCopyImage,
  copyImageBlob,
  type CopyOutcome,
  type ShareEnvironment,
} from '../../lib/shareExport';
import { useProjectStore } from '../../store/projectStore';
import type { ContextMenuItem } from '../canvas/ContextMenu';
import { showStudioToast, type StudioToastTone } from '../editor/studioToastStore';
import { readExportPrefs } from './exportPrefs';

export interface DesignImageSource {
  name: string;
  data: LabelNodeShape['data'];
  product: Product | null;
  settings: ProjectSettings;
  dpi: number;
  transparent: boolean;
}

export interface CopyDesignDeps {
  env?: ShareEnvironment | undefined;
  render(source: DesignImageSource): Promise<Blob>;
  notify(tone: StudioToastTone, message: string): unknown;
}

/** The design a copy acts on: the one being edited, else the selection, else the first. */
export function copyTargetNodeId(
  nodes: readonly Pick<LabelNodeShape, 'id' | 'selected'>[],
  editingLabelId: string | null,
): string | null {
  if (editingLabelId && nodes.some((node) => node.id === editingLabelId)) return editingLabelId;
  return (nodes.find((node) => node.selected) ?? nodes[0])?.id ?? null;
}

/** Reads the design and the image export settings at the moment of the click. */
export function designImageSource(nodeId: string): DesignImageSource | null {
  const state = useProjectStore.getState();
  const node = state.nodes.find((entry) => entry.id === nodeId);
  if (!node) return null;
  const prefs = readExportPrefs();
  return {
    name: node.data.name,
    data: node.data,
    product: node.data.productId ? (state.products[node.data.productId] ?? null) : null,
    settings: state.settings,
    dpi: prefs.dpi,
    transparent: effectiveTransparent(prefs.raster, prefs.transparent),
  };
}

async function renderDesignPng(source: DesignImageSource): Promise<Blob> {
  const [{ resolveLabelsForExport }, { exportLabelImage }] = await Promise.all([
    import('../../lib/pdfExport'),
    import('../../lib/pngExport'),
  ]);
  const [resolved] = await resolveLabelsForExport(
    [{ data: source.data, product: source.product }],
    source.settings,
  );
  return exportLabelImage(resolved!, source.dpi, {
    format: 'png',
    transparent: source.transparent,
  });
}

const defaultDeps: CopyDesignDeps = {
  render: renderDesignPng,
  notify: showStudioToast,
};

export function copiedMessage(source: Pick<DesignImageSource, 'name' | 'dpi'>): string {
  const name = source.name.trim();
  return `${name ? `Copied “${name}”` : 'Copied the design'} as a ${source.dpi} dpi PNG. Paste it anywhere.`;
}

/**
 * Copies a design as a PNG at the image export settings, with a toast while it
 * renders and for the outcome. Must be called straight from a click or key press.
 */
export function copyDesignImage(
  nodeId: string,
  deps: CopyDesignDeps = defaultDeps,
): Promise<CopyOutcome> {
  const source = designImageSource(nodeId);
  if (!source) {
    const message = 'That design no longer exists.';
    deps.notify('error', message);
    return Promise.resolve({ status: 'failed', reason: 'render', message });
  }
  const pending = copyImageBlob(deps.render(source), deps.env);
  deps.notify('working', 'Copying image…');
  return pending.then((outcome) => {
    if (outcome.status === 'copied') deps.notify('success', copiedMessage(source));
    else deps.notify('error', outcome.message);
    return outcome;
  });
}

/** The "Copy as image" entry for a design's context menu; absent where it can't work. */
export function copyImageMenuItems(
  nodeId: string,
  env?: ShareEnvironment,
  copy: (nodeId: string) => unknown = copyDesignImage,
): ContextMenuItem[] {
  if (!canCopyImage(env)) return [];
  return [
    {
      id: 'copy-image',
      label: 'Copy as image',
      icon: ClipboardCopyIcon,
      title: 'Copies a PNG at your image export resolution, ready to paste',
      onSelect: () => {
        copy(nodeId);
      },
    },
  ];
}
