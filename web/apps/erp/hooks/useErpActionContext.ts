import { useCallback } from 'react';
import { actionAvailable, type ErpActionContext } from '@erp/kit/actionRules';
import type { ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { callErpFunction, erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpSession } from './useErpSession';

/** Who is acting, for an action's `when`: everything but the time. */
export type ErpViewer = Omit<ErpActionContext, 'now'>;

const NOBODY: ErpViewer = {};

const objectOf = (value: unknown): Record<string, unknown> =>
  value && typeof value === 'object' ? (value as Record<string, unknown>) : {};
const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');
const distinct = (values: readonly string[]) => [...new Set(values.filter(Boolean))];

/**
 * The viewer from their account (`GET /auth/me`: id, session employee and
 * role) and their employee record in the open company
 * (`getMyEmployeeProfile`). Either may be missing.
 */
export function readViewer(me: unknown, myEmployee: unknown): ErpViewer {
  const account = objectOf(me);
  const userId = text(account['id']);
  return {
    ...(userId ? { userId } : {}),
    employeeIds: distinct([
      text(account['employee_id']),
      text(objectOf(objectOf(myEmployee)['employee'])['id']),
    ]),
    roles: distinct(
      [account['role_type'], account['base_role_type']].map((role) => text(role).toLowerCase()),
    ),
  };
}

async function loadViewer(signal: AbortSignal): Promise<ErpViewer> {
  const settle = <T>(read: Promise<T>) =>
    read.catch((err: unknown) => {
      if (signal.aborted) throw err;
      return null;
    });
  const [me, myEmployee] = await Promise.all([
    settle(
      erpRequest<unknown>('/api/v1/auth/me', { signal }).then((body) => unwrapData<unknown>(body)),
    ),
    settle(callErpFunction<unknown>('getMyEmployeeProfile', {}, signal)),
  ]);
  return readViewer(me, myEmployee);
}

/** The signed-in viewer in the open workspace; empty until it has loaded. */
export function useErpViewer(): ErpViewer {
  const session = useErpSession();
  const key = session.status === 'ready' ? `action-viewer:${session.epoch}` : null;
  return useErpResource(key, loadViewer).data ?? NOBODY;
}

/**
 * Whether an action is offered on a record now, for the viewer (its `when`).
 * Until the viewer has loaded, a rule about them offers the action.
 */
export function useActionAvailable(): (action: ErpEntityAction, record: ErpRecord) => boolean {
  const viewer = useErpViewer();
  return useCallback(
    (action: ErpEntityAction, record: ErpRecord) =>
      actionAvailable(action, record, { ...viewer, now: new Date() }),
    [viewer],
  );
}
