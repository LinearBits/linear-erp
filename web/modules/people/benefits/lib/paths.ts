import { erpModulePath } from '@erp/erpPaths';

export const plansPath = erpModulePath('benefits', 'plans');
export const enrollmentsPath = erpModulePath('benefits', 'enrollments');

export function planLink(id: string): string {
  return `${plansPath}?record=${encodeURIComponent(id)}`;
}
