import { useMemo } from 'react';
import type { TemplateValues } from '@linearbits/shared/templates';
import { useAuthOptional } from '@/platform/session/authContext';
import { useErpCompany } from '@erp/hooks/useErpSession';

/**
 * What every ERP template can fill by itself: the company and the person
 * writing. `record` adds what the open record knows and wins over both; it may
 * be a new object on every render.
 */
export function useTemplateFacts(record: TemplateValues = {}): {
  readonly facts: TemplateValues;
  readonly currency: string | undefined;
} {
  const company = useErpCompany();
  const sender = useAuthOptional()?.profile?.display_name ?? '';
  const key = JSON.stringify({ company: company?.name ?? '', sender, ...record });
  const facts = useMemo(() => JSON.parse(key) as TemplateValues, [key]);
  return { facts, currency: company?.currency };
}
