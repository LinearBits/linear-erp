// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpEntitySurface } from '@erp/kit/entity';
import { EntityTableSheets } from './EntityTableSheets';

vi.mock('./EntityFormSheetDialog', () => ({
  EntityFormSheetContainer: ({
    open,
    templateId,
    onPickRailTemplate,
  }: {
    readonly open: boolean;
    readonly templateId?: string | undefined;
    readonly onPickRailTemplate: (id: string) => void;
  }) =>
    open ? (
      <div>
        <span data-testid="tpl">{templateId ?? 'none'}</span>
        <button tabIndex={0} type="button" onClick={() => onPickRailTemplate('picked-template')}>
          Pick template
        </button>
      </div>
    ) : null,
}));

afterEach(cleanup);

const surface: ErpEntitySurface = {
  entity: 'Product',
  noun: 'Product',
  plural: 'Products',
  endpoint: '/Product',
  titleField: 'name',
  fields: [{ key: 'name', label: 'Name', type: 'text' }],
};

const baseProps = {
  surface,
  openRecord: null,
  fullRecordHasData: true,
  fullRecordError: null,
  fullRecordErrorStatus: null,
  recordLoading: false,
  recordUnavailable: false,
  busyAction: null,
  reason: '',
  actionValue: '',
  saving: false,
  formId: 'f1',
  formError: null,
  mayCreateInForm: true,
  context: { byKey: new Map(), currency: 'USD', formatMoney: (v: number) => String(v) },
  unsavedPrompt: null,
  bulkConfirm: null,
  selectedCount: 0,
  bulkBusy: null,
  automationsTarget: null,
  pendingDelete: null,
  deleting: false,
  recordTitle: (r: Record<string, unknown>) => String(r['name'] ?? ''),
  canDeleteRecord: () => false,
  canEditRecord: () => false,
  actionButtons: () => null,
  onCloseSheet: vi.fn(),
  onSetSheet: vi.fn(),
  onBackToRecord: vi.fn(),
  onSetReason: vi.fn(),
  onSetActionValue: vi.fn(),
  onSetFormDirty: vi.fn(),
  onClearRecordParam: vi.fn(),
  onReloadFullRecord: vi.fn(),
  onRunAction: vi.fn(async () => undefined),
  onSaveForm: vi.fn(async () => undefined),
  onRequestDelete: vi.fn(),
  onCloseDelete: vi.fn(),
  onConfirmDelete: vi.fn(async () => undefined),
  onRunBulk: vi.fn(async () => undefined),
  onCloseBulkConfirm: vi.fn(),
  onSetAutomationsTarget: vi.fn(),
};

describe('EntityTableSheets railTemplatePick lifecycle', () => {
  it('clears previous rail template pick when sheet closes and reopens with a new templateId', () => {
    const { rerender } = render(
      <EntityTableSheets
        {...baseProps}
        sheet={{ kind: 'form', record: null, templateId: 'url-tpl-1' }}
      />,
    );
    expect(screen.getByTestId('tpl').textContent).toBe('url-tpl-1');
    fireEvent.click(screen.getByRole('button', { name: 'Pick template' }));
    expect(screen.getByTestId('tpl').textContent).toBe('picked-template');

    rerender(<EntityTableSheets {...baseProps} sheet={{ kind: 'closed' }} />);
    rerender(
      <EntityTableSheets
        {...baseProps}
        sheet={{ kind: 'form', record: null, templateId: 'url-tpl-2' }}
      />,
    );
    expect(screen.getByTestId('tpl').textContent).toBe('url-tpl-2');
  });
});
