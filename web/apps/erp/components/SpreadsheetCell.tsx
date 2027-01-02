import { memo, useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react';
import { cn, useToast } from '@linearbits/sdk/ui';
import {
  isFieldEditable,
  isRecordLocked,
  titleFieldOf,
  type ErpEntityField,
  type ErpEntitySurface,
  type ErpRecord,
} from '@erp/kit/entity';
import { updateEntity } from '@erp-platform/api/client';
import { undoableEdit } from '@erp/hooks/undoableEdit';
import { useErpUndoActions } from '@erp/hooks/useErpUndo';
import { TableSwitch } from './TableSwitch';
import { errorText } from './useEntityTableParams';

const INLINE_EDIT_TYPES = new Set([
  'text',
  'number',
  'money',
  'email',
  'phone',
  'enum',
  'select',
  'status',
  'boolean',
]);

export function canInlineEditField(
  surface: ErpEntitySurface,
  field: ErpEntityField,
  record: ErpRecord,
  mayEdit: boolean,
  rowsHeld: boolean,
): boolean {
  if (!mayEdit || rowsHeld || record.archived === true) return false;
  if (typeof record.id !== 'string' || !record.id) return false;
  if (field.key === 'id' || field.readOnly) return false;
  if (!INLINE_EDIT_TYPES.has(field.type)) return false;
  if (field.type === 'enum' && (field.options?.length ?? 0) === 0) return false;
  if (isRecordLocked(surface, record)) return false;
  return isFieldEditable(surface, field, record);
}

function initialDraft(field: ErpEntityField, value: unknown): string {
  if (field.type === 'boolean') return value ? 'true' : 'false';
  if (value === null || value === undefined) return '';
  return String(value);
}

function parseDraft(
  field: ErpEntityField,
  draft: string,
): { ok: true; value: unknown } | { ok: false; error: string } {
  if (field.type === 'boolean') return { ok: true, value: draft === 'true' };
  if (field.type === 'number' || field.type === 'money') {
    const trimmed = draft.trim();
    if (trimmed === '') {
      return field.required
        ? { ok: false, error: `${field.label} is required.` }
        : { ok: true, value: null };
    }
    const n = Number(trimmed);
    if (!Number.isFinite(n)) return { ok: false, error: `${field.label} must be a valid number.` };
    return { ok: true, value: n };
  }
  const trimmed = draft.trim();
  if (field.required && trimmed === '') return { ok: false, error: `${field.label} is required.` };
  return { ok: true, value: trimmed };
}

/**
 * Compact inline toggle switch for boolean table cells with single-click
 * optimistic persistence, updated_at concurrency check, and Undo toast.
 */
const BooleanCellToggle = memo(function BooleanCellToggle({
  surface,
  field,
  record,
  mayEdit,
  rowsHeld,
  onSaved,
}: {
  readonly surface: ErpEntitySurface;
  readonly field: ErpEntityField;
  readonly record: ErpRecord;
  readonly mayEdit: boolean;
  readonly rowsHeld: boolean;
  readonly onSaved: () => void;
}) {
  const toast = useToast();
  const { pushUndo, versions } = useErpUndoActions();
  const editable = canInlineEditField(surface, field, record, mayEdit, rowsHeld);
  const current = record[field.key] === true;
  const title = record[titleFieldOf(surface)];
  const [optimistic, setOptimistic] = useState<{
    readonly recordId: unknown;
    readonly version: unknown;
    readonly base: boolean;
    readonly value: boolean;
  } | null>(null);
  const [saving, setSaving] = useState(false);
  const committingRef = useRef(false);

  if (
    optimistic &&
    (optimistic.recordId !== record.id ||
      optimistic.version !== record['updated_at'] ||
      optimistic.base !== current)
  ) {
    setOptimistic(null);
  }
  const checked = optimistic?.value ?? current;

  const toggle = async (next: boolean) => {
    if (!editable || committingRef.current || saving || typeof record.id !== 'string') return;
    committingRef.current = true;
    setOptimistic({
      recordId: record.id,
      version: record['updated_at'],
      base: current,
      value: next,
    });
    setSaving(true);
    try {
      const expected = typeof record['updated_at'] === 'string' ? record['updated_at'] : undefined;
      const saved = await updateEntity(surface.entity, record.id, { [field.key]: next }, expected);
      if (saved && field.key in saved && saved[field.key] !== next) {
        setOptimistic(null);
        onSaved();
        return;
      }
      onSaved();
      const label = `${field.label}: ${next ? 'On' : 'Off'}`;
      pushUndo({
        label,
        ...undoableEdit({
          versions,
          entity: surface.entity,
          id: record.id,
          edited: record,
          saved,
          before: { [field.key]: current },
          after: { [field.key]: next },
          onWritten: onSaved,
        }),
      });
    } catch (err) {
      setOptimistic(null);
      const status = (err as { status?: number } | null)?.status;
      if (status === 412) {
        toast.push('This record changed elsewhere. Reload and try again.', 'error');
      } else {
        toast.push(errorText(err, `Could not update ${field.label.toLowerCase()}.`), 'error');
      }
    } finally {
      committingRef.current = false;
      setSaving(false);
    }
  };

  return (
    <TableSwitch
      checked={checked}
      busy={saving}
      readOnly={!editable}
      label={`Toggle ${field.label}${typeof title === 'string' && title ? ` for ${title}` : ''}`}
      title={
        editable
          ? `${field.label}: ${checked ? 'On' : 'Off'} — click to toggle`
          : `${field.label}: ${checked ? 'Yes' : 'No'}`
      }
      onChange={(next) => void toggle(next)}
    />
  );
});

interface SpreadsheetCellProps {
  readonly surface: ErpEntitySurface;
  readonly field: ErpEntityField;
  readonly record: ErpRecord;
  readonly mayEdit: boolean;
  readonly rowsHeld: boolean;
  readonly onSaved: () => void;
  readonly children: ReactNode;
}

/**
 * Spreadsheet-grade inline quick-edit wrapper for table cells.
 * Boolean fields render directly as 1-click toggle switches; non-editable
 * cells bypass all hooks; other editable fields open an inline editor on
 * double-click or `e`/`F2` with optimistic version check (412), rule-refusal
 * messaging, and undo toast.
 */
export function SpreadsheetCell(props: SpreadsheetCellProps) {
  if (props.field.type === 'boolean') {
    return (
      <BooleanCellToggle
        surface={props.surface}
        field={props.field}
        record={props.record}
        mayEdit={props.mayEdit}
        rowsHeld={props.rowsHeld}
        onSaved={props.onSaved}
      />
    );
  }
  if (
    !canInlineEditField(props.surface, props.field, props.record, props.mayEdit, props.rowsHeld)
  ) {
    return <>{props.children}</>;
  }
  return <EditableSpreadsheetCell {...props} />;
}

const EditableSpreadsheetCell = memo(function EditableSpreadsheetCell({
  surface,
  field,
  record,
  onSaved,
  children,
}: SpreadsheetCellProps) {
  const toast = useToast();
  const { pushUndo, versions } = useErpUndoActions();
  const [editing, setEditing] = useState(false);
  const [saving, setSaving] = useState(false);
  const committingRef = useRef(false);
  const [draft, setDraft] = useState('');
  const inputRef = useRef<HTMLInputElement | HTMLSelectElement | null>(null);

  useEffect(() => {
    if (editing) inputRef.current?.focus();
  }, [editing]);

  const start = () => {
    setDraft(initialDraft(field, record[field.key]));
    setEditing(true);
  };

  const cancel = () => {
    if (!saving) setEditing(false);
  };

  const commit = async () => {
    if (committingRef.current || saving || typeof record.id !== 'string') return;
    const parsed = parseDraft(field, draft);
    if (!parsed.ok) {
      toast.push(parsed.error, 'error');
      return;
    }
    const previousValue = record[field.key];
    if (
      Object.is(parsed.value, previousValue) ||
      String(parsed.value ?? '') === String(previousValue ?? '')
    ) {
      setEditing(false);
      return;
    }
    committingRef.current = true;
    setSaving(true);
    try {
      const expected = typeof record['updated_at'] === 'string' ? record['updated_at'] : undefined;
      const saved = await updateEntity(
        surface.entity,
        record.id,
        { [field.key]: parsed.value },
        expected,
      );
      onSaved();
      setEditing(false);
      const label = `Updated ${field.label}`;
      toast.push(label, 'success');
      pushUndo({
        label,
        ...undoableEdit({
          versions,
          entity: surface.entity,
          id: record.id,
          edited: record,
          saved,
          before: { [field.key]: previousValue },
          after: { [field.key]: parsed.value },
          onWritten: onSaved,
        }),
      });
    } catch (err) {
      const status = (err as { status?: number } | null)?.status;
      if (status === 412) {
        toast.push('This record changed elsewhere. Reload and try again.', 'error');
        setEditing(false);
      } else {
        toast.push(errorText(err, `Could not update ${field.label.toLowerCase()}.`), 'error');
      }
    } finally {
      committingRef.current = false;
      setSaving(false);
    }
  };

  const onInputKeyDown = (event: KeyboardEvent<HTMLElement>) => {
    event.stopPropagation();
    if (event.key === 'Escape') {
      event.preventDefault();
      cancel();
    } else if (event.key === 'Enter') {
      event.preventDefault();
      void commit();
    }
  };

  if (editing) {
    const controlCls =
      'w-full min-w-[5rem] rounded-[var(--radius-sm)] border border-[var(--eh-line,var(--accent))] bg-panel px-1.5 py-0.5 text-sm text-ink focus:outline-none';
    const fieldType: string = field.type;
    if (fieldType === 'enum' || fieldType === 'select' || fieldType === 'status') {
      const hasCurrent = (field.options ?? []).some(
        (o) => (o.selectable !== false || o.value === draft) && o.value === draft,
      );
      return (
        <select
          ref={(el) => {
            inputRef.current = el;
          }}
          aria-label={`Edit ${field.label}`}
          disabled={saving}
          value={draft}
          className={controlCls}
          onClick={(e) => e.stopPropagation()}
          onChange={(e) => setDraft(e.target.value)}
          onBlur={() => void commit()}
          onKeyDown={onInputKeyDown}
        >
          {!hasCurrent && draft !== '' && <option value={draft}>{draft}</option>}
          {(field.options ?? [])
            .filter((o) => o.selectable !== false || o.value === draft)
            .map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
        </select>
      );
    }
    return (
      <input
        ref={(el) => {
          inputRef.current = el;
        }}
        type={field.type === 'number' || field.type === 'money' ? 'number' : 'text'}
        step={field.type === 'money' || field.type === 'number' ? 'any' : undefined}
        aria-label={`Edit ${field.label}`}
        disabled={saving}
        value={draft}
        className={cn(
          controlCls,
          (field.type === 'number' || field.type === 'money') && 'text-right tabular-nums',
        )}
        onClick={(e) => e.stopPropagation()}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={() => void commit()}
        onKeyDown={onInputKeyDown}
      />
    );
  }

  return (
    <span
      data-inline-editable={field.key}
      title="Double-click or press E to edit"
      onDoubleClick={(event) => {
        event.stopPropagation();
        start();
      }}
      onKeyDown={(event) => {
        if (
          event.key === 'F2' ||
          (event.key.toLowerCase() === 'e' && !event.metaKey && !event.ctrlKey && !event.altKey)
        ) {
          event.preventDefault();
          event.stopPropagation();
          start();
        }
      }}
      className="inline-block max-w-full cursor-text rounded-[2px] hover:outline hover:outline-1 hover:outline-dashed hover:outline-edge2"
    >
      {children}
    </span>
  );
});
