import { createContext, useContext } from 'react';
import type { ErpRecord } from '@erp/kit/entity';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { fetchPosUsers } from './posRegisterApi';
import { tillStaffMember } from './tillStaff';

/** The employee signed in at a paired terminal; unset on a signed-in till. */
export const TerminalPerson = createContext<string | undefined>(undefined);

/**
 * What the viewer may do on an open till, as the server decides it: `run` it
 * (their own, or any for somebody who manages the tills), only count and
 * `close` a colleague's (a supervisor), or only `look`.
 */
export type TillHold = 'run' | 'close' | 'look';

export function tillHold(
  session: ErpRecord,
  viewer: {
    readonly employeeId: string | undefined;
    readonly manages: boolean;
    readonly approves: boolean;
  },
): TillHold {
  // Until we know who is asking, the server has the last word.
  if (viewer.manages || !viewer.employeeId || session['cashier_id'] === viewer.employeeId) {
    return 'run';
  }
  return viewer.approves ? 'close' : 'look';
}

export function useTillHold(): (session: ErpRecord) => TillHold {
  const can = useErpCan();
  const atTerminal = useContext(TerminalPerson);
  const manages = can('pos:manage');
  const staff = useErpResource(
    manages || atTerminal !== undefined ? null : 'pos:users',
    fetchPosUsers,
  );
  const employeeId =
    atTerminal ?? staff.data?.map((row) => tillStaffMember(row)).find((m) => m.isYou)?.employeeId;
  return (session) => tillHold(session, { employeeId, manages, approves: can('pos:approve') });
}
