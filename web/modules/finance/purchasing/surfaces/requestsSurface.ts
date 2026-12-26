import { isViewersRecord } from '@erp/kit/actionRules';
import { defineEntitySurface, type ErpActionInput, type ErpRecord } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { REQUEST_STATUSES } from '../lib/options';
import { refreshPurchasing } from '../lib/refresh';

const OPEN = ['submitted'];

const decide =
  (action: 'decline' | 'cancel' | 'reopen') => async (record: ErpRecord, input: ErpActionInput) => {
    const result = await callErpFunction('decidePurchaseRequest', {
      purchase_request_id: record.id,
      action,
      ...(input.reason ? { reason: input.reason } : {}),
    });
    refreshPurchasing();
    return result;
  };

/** What people asked to have bought. A buyer orders it on the request's page. */
export const requestsSurface = defineEntitySurface({
  id: 'requests',
  entity: 'PurchaseRequest',
  title: 'Purchase requests',
  noun: 'Purchase request',
  description:
    'What people asked for. Anyone in the shop asks; a buyer turns the request into orders.',
  resource: 'purchaserequest',
  titleField: 'request_number',
  recordPage: 'request',
  createPage: 'new-request',
  defaultSort: '-created_at',
  searchFields: ['request_number', 'notes'],
  allowEdit: true,
  statusTabs: ['submitted', 'ordered', 'declined', 'cancelled'],
  initialStatus: 'submitted',
  actions: [
    {
      id: 'decline',
      label: 'Decline',
      from: OPEN,
      permission: 'purchaserequest:approve',
      danger: true,
      reason: { label: 'Why (the person who asked reads this)', required: true },
      confirm: 'What is already on an order stays there; the rest is not bought.',
      run: decide('decline'),
      done: 'Request declined',
    },
    {
      id: 'cancel',
      label: 'Cancel request',
      from: OPEN,
      danger: true,
      confirm: 'Nothing is bought for it.',
      run: decide('cancel'),
      done: 'Request cancelled',
      when: (record, ctx) => isViewersRecord(record, ctx, { users: ['created_by_id'] }),
      whenFields: ['created_by_id'],
      unavailableReason: 'Only the person who asked cancels a request',
    },
    {
      id: 'reopen',
      label: 'Reopen',
      from: ['declined', 'cancelled', 'ordered'],
      permission: 'purchaserequest:approve',
      confirm: 'It waits for a buyer again. Lines whose order was cancelled can be ordered anew.',
      run: decide('reopen'),
      done: 'Request reopened',
    },
  ],
  fields: [
    { key: 'request_number', label: 'Request', type: 'text', column: true, readOnly: true },
    {
      key: 'warehouse_id',
      label: 'For warehouse',
      type: 'ref',
      refEntity: 'Warehouse',
      column: true,
      editableIn: OPEN,
    },
    { key: 'needed_by', label: 'Needed by', type: 'date', column: true, editableIn: OPEN },
    { key: 'notes', label: 'Notes', type: 'longtext', column: true, editableIn: OPEN },
    { key: 'created_at', label: 'Asked', type: 'datetime', column: true, readOnly: true },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      readOnly: true,
      options: REQUEST_STATUSES,
    },
    {
      key: 'decision_reason',
      label: 'Why declined',
      type: 'text',
      column: false,
      readOnly: true,
    },
    { key: 'decided_at', label: 'Settled', type: 'datetime', column: false, readOnly: true },
  ],
});
