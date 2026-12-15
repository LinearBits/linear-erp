import { erpModulePath } from '@erp/erpPaths';

export const goalsPath = erpModulePath('performance', 'goals');
export const reviewsPath = erpModulePath('performance', 'reviews');

export function goalLink(id: string): string {
  return `${goalsPath}?record=${encodeURIComponent(id)}`;
}

export function reviewLink(id: string): string {
  return `${reviewsPath}?record=${encodeURIComponent(id)}`;
}
