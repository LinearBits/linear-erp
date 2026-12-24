import { erpModulePath } from '@erp/erpPaths';

const shiftsPath = erpModulePath('scheduling', 'shifts');
const schedulesPath = erpModulePath('scheduling', 'schedules');

export const newShiftPath = `${shiftsPath}?new=1`;
export const newSchedulePath = `${schedulesPath}?new=1`;

export function shiftLink(id: string): string {
  return `${shiftsPath}?record=${encodeURIComponent(id)}`;
}

export function scheduleLink(id: string): string {
  return `${schedulesPath}?record=${encodeURIComponent(id)}`;
}
