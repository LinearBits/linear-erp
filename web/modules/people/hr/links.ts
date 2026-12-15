import { erpModulePath } from '@erp/erpPaths';

/** Links from the HR screens to an employee's profile and to records on list screens. */

export const profileLink = (id: string) =>
  `${erpModulePath('hr', 'profile')}?id=${encodeURIComponent(id)}`;

/** One record's sheet on a list screen (`module` defaults to HR). */
export const recordLink = (surface: string, id: unknown, module = 'hr') =>
  `${erpModulePath(module, surface)}?record=${encodeURIComponent(String(id ?? ''))}`;

/** A module's list screen narrowed to one employee; `extra` appends `&key=value` pairs. */
export const employeeListLink = (module: string, surface: string, employeeId: string, extra = '') =>
  `${erpModulePath(module, surface)}?f.employee_id=${encodeURIComponent(employeeId)}${extra}`;

/** A department on the org chart (department view, focused on it). */
export const departmentOrgLink = (departmentId: string) =>
  `${erpModulePath('hr', 'org-chart')}?view=departments&focus=${encodeURIComponent(`dept:${departmentId}`)}`;

/** The employees list narrowed to one department. */
export const departmentStaffLink = (departmentId: string) =>
  `${erpModulePath('hr', 'employees')}?f.department_id=${encodeURIComponent(departmentId)}`;
