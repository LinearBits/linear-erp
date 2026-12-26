import {
  ClipboardPasteIcon,
  CopyIcon,
  CopyPlusIcon,
  EyeIcon,
  EyeOffIcon,
  LockIcon,
  LockOpenIcon,
  LogOutIcon,
  PaintBucketIcon,
  PipetteIcon,
  ScissorsIcon,
  ShapesIcon,
  SquareDashedMousePointerIcon,
  Trash2Icon,
  TypeIcon,
} from 'lucide-react';
import type { AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import type { LabelData } from '../../lib/types';
import {
  copyElementsToClipboard,
  hasElementsOnClipboard,
  pasteElementsFromClipboard,
  pasteElementsFromClipboardAt,
} from '../../lib/elementClipboard';
import { useProjectStore } from '../../store/projectStore';
import { openContextMenu, type ContextMenuItem } from './ContextMenu';
import { copyImageMenuItems } from '../export/copyDesignImage';
import { formatShortcut } from '../editor/editorChrome';
import {
  copySelectionStyle,
  copyStyleBlocker,
  pasteSelectionStyle,
  pasteStyleBlocker,
  selectSameBlocker,
  selectSameInDesign,
  selectSameSummary,
  selectionTarget,
} from '../editor/selectionCommands';
import { elementDisplayName } from '../inspector/inspectorMath';
import { lockMenuTitles, PLATFORM, stackMenuItems } from './elementLayerModel';

function pasteMenuItem(
  nodeId: string,
  data: LabelData,
  label: string,
  runtime: AppRuntime,
  at: { xMm: number; yMm: number } | null = null,
): ContextMenuItem {
  const clipboardFilled = hasElementsOnClipboard(runtime);
  return {
    id: 'paste',
    label,
    hint: formatShortcut('mod+v', PLATFORM),
    icon: ClipboardPasteIcon,
    disabled: !clipboardFilled,
    title: clipboardFilled ? undefined : 'Nothing has been copied yet',
    onSelect: () => {
      const pasted = at
        ? pasteElementsFromClipboardAt(at, data.size.widthMm, data.size.heightMm, runtime)
        : pasteElementsFromClipboard(runtime);
      if (pasted.length > 0) useProjectStore.getState().addElements(nodeId, pasted);
    },
  };
}

export function openElementContextMenu({
  event,
  nodeId,
  data,
  selectedIds,
  setSelected,
  elementId,
  runtime,
}: {
  event: React.MouseEvent;
  nodeId: string;
  data: LabelData;
  selectedIds: string[];
  setSelected(ids: string[]): void;
  elementId: string;
  runtime: AppRuntime;
}): void {
  event.preventDefault();
  event.stopPropagation();
  const ids = selectedIds.includes(elementId) ? selectedIds : [elementId];
  if (!selectedIds.includes(elementId)) setSelected(ids);
  const chosen = data.elements.filter((entry) => ids.includes(entry.id));
  if (chosen.length === 0) return;

  const store = useProjectStore.getState();
  const allLocked = chosen.every((entry) => entry.locked === true);
  const allHidden = chosen.every((entry) => entry.hidden === true);
  const single = chosen.length === 1 ? chosen[0] : null;
  const titles = lockMenuTitles(chosen.length);
  const target = selectionTarget(nodeId, data.elements, ids);
  const copyStyleReason = copyStyleBlocker(target);
  const pasteStyleReason = pasteStyleBlocker(target);
  const sameTypeReason = selectSameBlocker(target, 'type');
  const sameFontReason = selectSameBlocker(target, 'font');

  const items: ContextMenuItem[] = [
    {
      id: 'duplicate',
      label: 'Duplicate',
      hint: formatShortcut('mod+d', PLATFORM),
      icon: CopyPlusIcon,
      onSelect: () => store.duplicateElements(nodeId, ids),
    },
    {
      id: 'copy',
      label: 'Copy',
      hint: formatShortcut('mod+c', PLATFORM),
      icon: CopyIcon,
      onSelect: () => copyElementsToClipboard(chosen, runtime),
    },
    {
      id: 'cut',
      label: 'Cut',
      hint: formatShortcut('mod+x', PLATFORM),
      icon: ScissorsIcon,
      disabled: allLocked,
      title: allLocked ? titles.locked : undefined,
      onSelect: () => {
        copyElementsToClipboard(chosen, runtime);
        store.removeElements(nodeId, ids);
      },
    },
    pasteMenuItem(nodeId, data, 'Paste', runtime),
    {
      id: 'copy-style',
      label: 'Copy style',
      hint: formatShortcut('mod+alt+c', PLATFORM),
      icon: PipetteIcon,
      dividerBefore: true,
      disabled: copyStyleReason !== null,
      title: copyStyleReason ?? "Copy this element's look to paste elsewhere",
      onSelect: () => copySelectionStyle(target),
    },
    {
      id: 'paste-style',
      label: 'Paste style',
      hint: formatShortcut('mod+alt+v', PLATFORM),
      icon: PaintBucketIcon,
      disabled: pasteStyleReason !== null,
      title: pasteStyleReason ?? 'Apply the copied look to the selection',
      onSelect: () => pasteSelectionStyle(target),
    },
    {
      id: 'select-same-type',
      label: 'Select same type',
      icon: ShapesIcon,
      dividerBefore: true,
      disabled: sameTypeReason !== null,
      title: sameTypeReason ?? selectSameSummary(target, 'type'),
      onSelect: () => selectSameInDesign(target, 'type'),
    },
    {
      id: 'select-same-font',
      label: 'Select same font',
      icon: TypeIcon,
      disabled: sameFontReason !== null,
      title: sameFontReason ?? selectSameSummary(target, 'font'),
      onSelect: () => selectSameInDesign(target, 'font'),
    },
    ...stackMenuItems(target),
    {
      id: 'lock',
      label: allLocked ? 'Unlock' : 'Lock',
      hint: formatShortcut('mod+l', PLATFORM),
      icon: allLocked ? LockOpenIcon : LockIcon,
      dividerBefore: true,
      title: allLocked ? titles.unlock : titles.lock,
      onSelect: () => store.toggleElementsLocked(nodeId, ids),
    },
    {
      id: 'hide',
      label: allHidden ? 'Show' : 'Hide',
      hint: formatShortcut('mod+shift+h', PLATFORM),
      icon: allHidden ? EyeIcon : EyeOffIcon,
      title: allHidden ? titles.show : titles.hide,
      onSelect: () => store.toggleElementsHidden(nodeId, ids),
    },
    {
      id: 'delete',
      label: 'Delete',
      hint: formatShortcut('del', PLATFORM),
      icon: Trash2Icon,
      dividerBefore: true,
      danger: true,
      disabled: allLocked,
      title: allLocked ? titles.locked : undefined,
      onSelect: () => store.removeElements(nodeId, ids),
    },
  ];

  openContextMenu(
    {
      x: event.clientX,
      y: event.clientY,
      label: single ? `${elementDisplayName(single)} element` : `${chosen.length} elements`,
      items,
    },
    runtime,
  );
}

export function openLabelContextMenu({
  event,
  nodeId,
  data,
  at,
  runtime,
}: {
  event: React.MouseEvent;
  nodeId: string;
  data: LabelData;
  at: { xMm: number; yMm: number } | null;
  runtime: AppRuntime;
}): void {
  event.preventDefault();
  // Without this the node-level handler would replace this menu with its own.
  event.stopPropagation();
  const store = useProjectStore.getState();
  const empty = data.elements.length === 0;
  const nothingToSelect = data.elements.every((element) => element.hidden);

  openContextMenu(
    {
      x: event.clientX,
      y: event.clientY,
      label: `${data.name} design`,
      items: [
        pasteMenuItem(nodeId, data, 'Paste here', runtime, at),
        {
          id: 'select-all',
          label: 'Select all elements',
          hint: formatShortcut('mod+a', PLATFORM),
          icon: SquareDashedMousePointerIcon,
          disabled: empty || nothingToSelect,
          title: empty
            ? 'This design has no elements yet'
            : nothingToSelect
              ? 'Every element here is hidden — show one from the Layers list'
              : undefined,
          onSelect: () =>
            store.setSelectedElements(
              data.elements.filter((element) => !element.hidden).map((element) => element.id),
            ),
        },
        ...copyImageMenuItems(nodeId),
        {
          id: 'finish',
          label: 'Finish editing',
          hint: formatShortcut('esc', PLATFORM),
          icon: LogOutIcon,
          dividerBefore: true,
          onSelect: () => store.setEditingLabel(null),
        },
      ],
    },
    runtime,
  );
}
