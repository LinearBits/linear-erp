import type { TemplateValues } from '@linearbits/shared/templates';
import type { ErpRecord } from '@erp/kit/entity';
import { useTemplateFacts } from '@erp/components/templates/useTemplateFacts';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { fetchEntitiesById, getEntity } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { letterhead, readerFacts, READERS, type LetterReader } from '../lib/letterFacts';

const nameOf = async (
  entity: string,
  id: unknown,
  field: string,
  signal: AbortSignal,
): Promise<string | undefined> => {
  if (typeof id !== 'string' || !id) return undefined;
  // Someone who may open the employee may still not see the departments.
  const [record] = await fetchEntitiesById(entity, [id], signal, ['id', field]).catch(() => []);
  const name = (record as ErpRecord | undefined)?.[field];
  return typeof name === 'string' ? name : undefined;
};

/** What the chosen person and the company fill in, and the head of the paper. */
export function useLetterFacts(reader: LetterReader, id: string) {
  const company = useErpCompany();
  const canSeePay = useErpCan()('employeecompensation:view');
  const entity = READERS.find((item) => item.value === reader)?.entity ?? '';
  const details = useReviewResource(
    company?.id ? `entity:Company:letterhead:${company.id}` : null,
    (signal) => getEntity('Company', company?.id ?? '', signal),
  );
  const person = useReviewResource(
    entity && id ? `entity:${entity}:letter:${id}` : null,
    async (signal) => {
      const record = await getEntity(entity, id, signal);
      const staff = reader === 'employee';
      const [department, manager] = await Promise.all([
        staff ? nameOf('Department', record['department_id'], 'name', signal) : undefined,
        staff ? nameOf('Employee', record['manager_id'], 'full_name', signal) : undefined,
      ]);
      return { record, department, manager };
    },
  );
  const head = letterhead(details.data, company?.name ?? '');
  const own: TemplateValues = readerFacts(reader, person.data?.record, {
    canSeePay,
    department: person.data?.department,
    manager: person.data?.manager,
  });
  const { facts, currency } = useTemplateFacts({
    company_email: head.email,
    company_phone: head.phone,
    ...own,
  });
  return {
    facts,
    currency,
    head,
    /** The fields the chosen record answers. */
    known: Object.keys(own).filter((key) => own[key]),
    loading: Boolean(entity && id) && person.loading,
    error: entity && id ? (person.lastError ?? person.error) : null,
    canSeePay,
  };
}
