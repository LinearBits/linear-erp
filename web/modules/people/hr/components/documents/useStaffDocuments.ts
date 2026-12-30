import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import {
  CONTRACT_FIELDS,
  DOCUMENT_FIELDS,
  readStaffDates,
  toStaffContract,
  toStaffDocument,
} from '../../lib/staffDocuments';

const MOST = 100;

/** One employee's documents, soonest to run out first. */
export function useStaffDocuments(employeeId: string | null) {
  return useErpResource(
    employeeId ? `entity:EmployeeDocument:hr-of:${employeeId}` : null,
    async (signal) => {
      const page = await listEntities('EmployeeDocument', {
        filter: { employee_id: employeeId ?? '' },
        fields: DOCUMENT_FIELDS,
        sort: 'expires_on',
        size: MOST,
        signal,
      });
      return page.items.map(toStaffDocument).filter((d) => d !== null);
    },
  );
}

/** One employee's contracts, newest first. */
export function useStaffContracts(employeeId: string | null) {
  return useErpResource(
    employeeId ? `entity:EmploymentContract:hr-of:${employeeId}` : null,
    async (signal) => {
      const page = await listEntities('EmploymentContract', {
        filter: { employee_id: employeeId ?? '' },
        fields: CONTRACT_FIELDS,
        sort: '-starts_on',
        size: MOST,
        signal,
      });
      return page.items.map(toStaffContract).filter((c) => c !== null);
    },
  );
}

/** What runs out within `days`, and what already did (`enabled` false skips the read). */
export function useStaffDates(days: number, enabled: boolean) {
  return useReviewResource(enabled ? `hr:staff-dates:${days}` : null, async (signal) =>
    readStaffDates(
      await callErpFunction<unknown>('getStaffDatesComingUp', { within_days: days }, signal),
    ),
  );
}
