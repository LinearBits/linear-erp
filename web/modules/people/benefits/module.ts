import { HeartHandshakeIcon, LayoutDashboardIcon } from 'lucide-react';
import { saveStatus } from '@erp/components/entityActions';
import { localIsoDay } from '@erp/kit/days';
import { defineEntitySurface, type ErpRecord } from '@erp/kit/entity';
import { defineModule } from '@linearbits/sdk';
import { callErpFunction } from '@erp-platform/api/client';

/** Coverage ends on the company's today, or on its start date when it has not started yet. */
function endCoverage(record: ErpRecord, input: { readonly reason?: string | undefined }) {
  const start =
    typeof record['enrollment_date'] === 'string' ? record['enrollment_date'].slice(0, 10) : '';
  const now = localIsoDay();
  return callErpFunction('terminateBenefitEnrollment', {
    id: record.id,
    end_date: start > now ? start : now,
    ...(input.reason ? { reason: input.reason } : {}),
  });
}

/**
 * Benefits (linear-erp `domains/benefits`). Costs are monthly amounts in the
 * company currency; payroll deducts the employee cost (before tax on a pre-tax
 * plan) and books the employer cost. Only active plans take enrollments.
 */
export default defineModule({
  id: 'benefits',
  suite: 'people',
  title: 'Benefits',
  description: 'Benefit plans and the employees enrolled in them.',
  icon: HeartHandshakeIcon,
  category: 'People',
  order: 40,
  pages: [
    {
      path: '',
      title: 'Benefits hub',
      permission: 'benefit_plans:view',
      icon: LayoutDashboardIcon,
      load: () => import('./pages/BenefitsHubPage'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'plans',
      entity: 'BenefitPlan',
      title: 'Benefit plans',
      noun: 'Benefit plan',
      description: 'Medical, retirement, and other plans, with what they cost each month.',
      resource: 'benefit_plans',
      titleField: 'name',
      defaultSort: 'name',
      searchFields: ['name', 'plan_code', 'provider_name'],
      allowCreate: true,
      allowEdit: true,
      allowDelete: true,
      statusTabs: ['active', 'draft', 'retired'],
      loadPresets: () => import('./lib/benefitPresets').then((m) => m.BENEFIT_PLAN_PRESETS),
      loadStarterTemplates: () =>
        import('./lib/benefitPresets').then((m) => m.BENEFIT_PLAN_STARTERS),
      actions: [
        {
          id: 'activate',
          label: 'Activate',
          from: ['draft', 'retired'],
          run: saveStatus('BenefitPlan', 'active'),
          done: 'Plan active: it takes enrollments',
        },
        {
          id: 'retire',
          label: 'Retire',
          from: ['active'],
          danger: true,
          confirm:
            'A retired plan takes no new enrollments. A plan with active enrollments cannot be retired.',
          run: saveStatus('BenefitPlan', 'retired'),
          done: 'Plan retired',
        },
      ],
      fields: [
        {
          key: 'plan_code',
          label: 'Code',
          type: 'text',
          required: true,
          column: true,
          placeholder: 'MED-STD',
        },
        {
          key: 'name',
          label: 'Plan',
          type: 'text',
          required: true,
          column: true,
          placeholder: 'Medical insurance',
        },
        {
          key: 'plan_type',
          label: 'Type',
          type: 'enum',
          required: true,
          column: true,
          defaultValue: 'medical',
          options: [
            { value: 'medical', label: 'Medical' },
            { value: 'dental', label: 'Dental' },
            { value: 'vision', label: 'Vision' },
            { value: 'retirement', label: 'Retirement' },
            { value: 'life', label: 'Life' },
            { value: 'wellness', label: 'Wellness' },
          ],
        },
        {
          key: 'provider_name',
          label: 'Provider',
          type: 'text',
          column: true,
          placeholder: 'Northwind Insurance',
        },
        {
          key: 'employee_cost',
          label: 'Employee cost / month',
          type: 'money',
          column: true,
          defaultValue: 0,
          placeholder: '40',
        },
        {
          key: 'employer_cost',
          label: 'Employer cost / month',
          type: 'money',
          column: true,
          defaultValue: 0,
          placeholder: '120',
        },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          form: false,
          options: [
            { value: 'draft', label: 'Draft', tone: 'neutral' },
            { value: 'active', label: 'Active', tone: 'good' },
            { value: 'retired', label: 'Retired', tone: 'warn' },
          ],
        },
        {
          key: 'pre_tax',
          label: 'Pre-tax deduction',
          type: 'boolean',
          column: false,
          defaultValue: false,
        },
        {
          key: 'description',
          label: 'Description',
          type: 'longtext',
          column: false,
          placeholder: 'What is covered, and how to claim.',
        },
      ],
    }),
    defineEntitySurface({
      id: 'enrollments',
      entity: 'BenefitEnrollment',
      title: 'Benefit enrollments',
      noun: 'Enrollment',
      description: 'Who is covered by which plan, at what level, and from when.',
      resource: 'benefit_enrollments',
      titleField: 'employee_id',
      defaultSort: '-enrollment_date',
      searchFields: ['employee_id', 'description', 'termination_reason', 'status'],
      allowCreate: true,
      allowEdit: true,
      allowDelete: true,
      deletableIn: ['terminated'],
      statusTabs: ['active', 'terminated'],
      actions: [
        {
          id: 'end',
          label: 'End coverage',
          from: ['active'],
          danger: true,
          confirm:
            'Coverage ends today, or on its start date if it has not started. Payroll stops the deduction after it.',
          reason: { label: 'Reason (optional)' },
          run: endCoverage,
          done: 'Coverage ended',
        },
      ],
      loadPresets: () => import('./lib/benefitPresets').then((m) => m.BENEFIT_ENROLLMENT_PRESETS),
      fields: [
        // Who and which plan are fixed once enrolled: the server refuses a change.
        {
          key: 'employee_id',
          form: 'create',
          label: 'Employee',
          type: 'ref',
          refEntity: 'Employee',
          required: true,
          column: true,
        },
        {
          key: 'benefit_plan_id',
          form: 'create',
          label: 'Plan',
          type: 'ref',
          refEntity: 'BenefitPlan',
          refFilter: { status: 'active' },
          autoSelect: 'sole',
          required: true,
          column: true,
        },
        {
          key: 'coverage_level',
          editableIn: ['active'],
          label: 'Coverage',
          type: 'enum',
          column: true,
          defaultValue: 'employee',
          options: [
            { value: 'employee', label: 'Employee only' },
            { value: 'employee_spouse', label: 'Employee + spouse' },
            { value: 'employee_children', label: 'Employee + children' },
            { value: 'family', label: 'Family' },
          ],
        },
        {
          key: 'enrollment_date',
          editableIn: ['active'],
          label: 'Coverage starts',
          type: 'date',
          required: true,
          column: true,
          defaultFrom: 'today',
        },
        { key: 'end_date', label: 'Coverage ends', type: 'date', column: true, readOnly: true },
        {
          key: 'employee_cost',
          editableIn: ['active'],
          label: 'Employee cost / month',
          type: 'money',
          column: true,
          hint: 'Blank: the plan’s cost.',
          placeholder: '40',
        },
        {
          key: 'employer_cost',
          editableIn: ['active'],
          label: 'Employer cost / month',
          type: 'money',
          column: false,
          hint: 'Blank: the plan’s cost.',
          placeholder: '120',
        },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          readOnly: true,
          options: [
            { value: 'active', label: 'Active', tone: 'good', selectable: false },
            { value: 'terminated', label: 'Ended', tone: 'neutral', selectable: false },
          ],
        },
        {
          key: 'termination_reason',
          label: 'Ended because',
          type: 'longtext',
          column: false,
          readOnly: true,
        },
        {
          key: 'description',
          editableIn: ['active'],
          label: 'Notes',
          type: 'longtext',
          column: false,
          placeholder: 'Names of the family members covered.',
        },
      ],
    }),
  ],
});
