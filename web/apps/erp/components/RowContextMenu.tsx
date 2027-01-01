import { useEffect, useEffectEvent, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import {
  CopyIcon,
  EyeIcon,
  Link2Icon,
  PencilIcon,
  Trash2Icon,
  WorkflowIcon,
  ZapIcon,
  type LucideIcon,
} from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_SHELL } from '@linearbits/sdk/ui';
import type { ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { useAutomationAccess } from './automationAccess';

export interface RowContextMenuState {
  readonly record: ErpRecord;
  readonly x: number;
  readonly y: number;
}

interface MenuEntry {
  readonly id: string;
  readonly label: string;
  readonly icon: LucideIcon;
  readonly danger?: boolean | undefined;
  readonly dividerBefore?: boolean | undefined;
  readonly onSelect: () => void;
}

const MENU_MIN_W = 200;
const EDGE_GAP = 8;

/** Clamps a floating context menu inside the viewport so it never clips off-screen. */
export function clampContextMenuPosition(
  x: number,
  y: number,
  width: number,
  height: number,
  vw: number,
  vh: number,
): { readonly left: number; readonly top: number } {
  const left = Math.max(EDGE_GAP, Math.min(x, vw - width - EDGE_GAP));
  const top = Math.max(EDGE_GAP, Math.min(y, vh - height - EDGE_GAP));
  return { left, top };
}

/**
 * Accessible, viewport-clamped row right-click context menu for entity tables
 * and mobile cards (ported from archived linear-erp `context-menu.tsx` &
 * `RowActionsMenu.tsx`). Supports keyboard arrow navigation, Home/End, Escape,
 * and click-outside dismissal.
 */
export function RowContextMenu({
  state,
  recordTitle,
  canEdit,
  canDuplicate,
  canDelete,
  actions,
  onOpen,
  onEdit,
  onDuplicate,
  onCopyLink,
  onAutomations,
  onRunAction,
  onDelete,
  onClose,
}: {
  readonly state: RowContextMenuState | null;
  readonly recordTitle: string;
  readonly canEdit: boolean;
  readonly canDuplicate: boolean;
  readonly canDelete: boolean;
  readonly actions: readonly ErpEntityAction[];
  readonly onOpen: (record: ErpRecord) => void;
  readonly onEdit: (record: ErpRecord) => void;
  readonly onDuplicate: (record: ErpRecord) => void;
  readonly onCopyLink: (record: ErpRecord) => void;
  readonly onAutomations: (record: ErpRecord) => void;
  readonly onRunAction: (record: ErpRecord, action: ErpEntityAction) => void;
  readonly onDelete: (record: ErpRecord) => void;
  readonly onClose: () => void;
}) {
  const automationAccess = useAutomationAccess();
  const menuRef = useRef<HTMLDivElement>(null);
  const [pos, setPos] = useState<{ left: number; top: number } | null>(null);

  useLayoutEffect(() => {
    if (!state) {
      setPos(null);
      return;
    }
    const el = menuRef.current;
    const width = el?.offsetWidth || MENU_MIN_W;
    const height = el?.offsetHeight || 220;
    setPos(
      clampContextMenuPosition(
        state.x,
        state.y,
        width,
        height,
        window.innerWidth,
        window.innerHeight,
      ),
    );
  }, [state]);

  const close = useEffectEvent(onClose);
  useEffect(() => {
    if (!state) return undefined;
    const opener = document.activeElement;
    const first = menuRef.current?.querySelector<HTMLButtonElement>('button[role="menuitem"]');
    first?.focus({ preventScroll: true });
    const closeAndReturn = () => {
      close();
      if (opener instanceof HTMLElement && opener.isConnected)
        opener.focus({ preventScroll: true });
    };

    const onPointerDown = (event: PointerEvent) => {
      if (menuRef.current?.contains(event.target as Node)) return;
      close();
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        closeAndReturn();
        return;
      }
      if (event.key === 'Tab') {
        event.preventDefault();
        closeAndReturn();
        return;
      }
      const buttons = [
        ...(menuRef.current?.querySelectorAll<HTMLButtonElement>('button[role="menuitem"]') ?? []),
      ];
      if (buttons.length === 0) return;
      const idx = buttons.indexOf(document.activeElement as HTMLButtonElement);
      if (event.key === 'ArrowDown') {
        event.preventDefault();
        buttons[(idx + 1) % buttons.length]?.focus();
      } else if (event.key === 'ArrowUp') {
        event.preventDefault();
        buttons[(idx - 1 + buttons.length) % buttons.length]?.focus();
      } else if (event.key === 'Home') {
        event.preventDefault();
        buttons[0]?.focus();
      } else if (event.key === 'End') {
        event.preventDefault();
        buttons[buttons.length - 1]?.focus();
      }
    };
    const onScroll = (event: Event) => {
      if (event.target instanceof Node && menuRef.current?.contains(event.target)) return;
      close();
    };

    window.addEventListener('pointerdown', onPointerDown, true);
    window.addEventListener('keydown', onKeyDown, true);
    window.addEventListener('scroll', onScroll, true);
    return () => {
      window.removeEventListener('pointerdown', onPointerDown, true);
      window.removeEventListener('keydown', onKeyDown, true);
      window.removeEventListener('scroll', onScroll, true);
    };
  }, [state]);

  if (!state) return null;
  const { record } = state;

  const entries: MenuEntry[] = [
    { id: 'open', label: 'Open details', icon: EyeIcon, onSelect: () => onOpen(record) },
    ...(canEdit
      ? [{ id: 'edit', label: 'Edit', icon: PencilIcon, onSelect: () => onEdit(record) }]
      : []),
    ...(canDuplicate
      ? [
          {
            id: 'duplicate',
            label: 'Duplicate',
            icon: CopyIcon,
            onSelect: () => onDuplicate(record),
          },
        ]
      : []),
    { id: 'copy-link', label: 'Copy link', icon: Link2Icon, onSelect: () => onCopyLink(record) },
    ...(typeof record.id === 'string' && automationAccess.any
      ? [
          {
            id: 'automations',
            label: 'Automations',
            icon: WorkflowIcon,
            onSelect: () => onAutomations(record),
          },
        ]
      : []),
    ...actions.map((action, index) => ({
      id: `action:${action.id}`,
      label: action.label,
      icon: ZapIcon,
      danger: action.danger,
      dividerBefore: index === 0,
      onSelect: () => onRunAction(record, action),
    })),
    ...(canDelete
      ? [
          {
            id: 'delete',
            label: 'Delete',
            icon: Trash2Icon,
            danger: true,
            dividerBefore: true,
            onSelect: () => onDelete(record),
          },
        ]
      : []),
  ];

  const menu = (
    <div
      ref={menuRef}
      role="menu"
      aria-label={`Actions for ${recordTitle}`}
      data-erp-popup=""
      data-print="hide"
      style={{
        position: 'fixed',
        left: `${pos?.left ?? state.x}px`,
        top: `${pos?.top ?? state.y}px`,
        minWidth: `${MENU_MIN_W}px`,
        maxHeight: `calc(100dvh - ${EDGE_GAP * 2}px)`,
      }}
      className={cn(
        RADIUS_SHELL,
        'erp-context-menu z-[var(--z-popover)] flex flex-col gap-0.5 overflow-y-auto border border-border-overlay bg-overlay p-1 text-ink shadow-theme-lg',
      )}
    >
      <p className="heading-meta truncate border-b border-border-muted px-2 py-1 text-foreground-lighter">
        {recordTitle}
      </p>
      {entries.map((entry) => {
        const Icon = entry.icon;
        return (
          <div key={entry.id}>
            {entry.dividerBefore && <div className="my-1 border-t border-border-muted" />}
            <button
              tabIndex={0}
              type="button"
              role="menuitem"
              onClick={() => {
                onClose();
                entry.onSelect();
              }}
              className={cn(
                chromeText.sm,
                focusRing,
                'flex w-full items-center gap-2 rounded px-2 py-1.5 text-start transition-colors',
                entry.danger
                  ? 'text-bad hover:bg-badbg'
                  : 'text-ink2 hover:bg-surface-200 hover:text-ink',
              )}
            >
              <Icon aria-hidden="true" className="size-3.5 shrink-0" />
              <span className="truncate">{entry.label}</span>
            </button>
          </div>
        );
      })}
    </div>
  );

  return typeof document === 'undefined' ? menu : createPortal(menu, document.body);
}
