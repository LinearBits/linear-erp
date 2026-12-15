import { erpModulePath } from '@erp/erpPaths';

export const coursesPath = () => erpModulePath('training', 'courses');
export const enrollmentsPath = () => erpModulePath('training', 'enrollments');

export const courseLink = (id: string) => `${coursesPath()}?record=${encodeURIComponent(id)}`;
export const enrollmentLink = (id: string) =>
  `${enrollmentsPath()}?record=${encodeURIComponent(id)}`;
