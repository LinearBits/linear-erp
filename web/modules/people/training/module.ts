import { GraduationCapIcon, LayoutDashboardIcon } from 'lucide-react';
import { callForRecord, saveStatus } from '@erp/components/entityActions';
import { defineEntitySurface } from '@erp/kit/entity';
import { defineModule } from '@linearbits/sdk';
import { RENEWAL_MONTHS_OPTIONS } from './lib/formChoices';

/** An enrollment changes while assigned or in progress; completed and cancelled are final. */
const OPEN_ENROLLMENT = ['assigned', 'in_progress'];

/**
 * Training (linear-erp `domains/training`). Courses move draft → active →
 * retired; only active courses take enrollments. An enrollment's progress
 * (start, completion, score, expiry) is set by the enrollment functions.
 */
export default defineModule({
  id: 'training',
  suite: 'people',
  title: 'Training',
  description: 'Courses and the employees assigned to them.',
  icon: GraduationCapIcon,
  category: 'People',
  order: 60,
  pages: [
    {
      path: '',
      title: 'Training hub',
      permission: 'training_courses:view',
      icon: LayoutDashboardIcon,
      load: () => import('./pages/TrainingHubPage'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'courses',
      entity: 'TrainingCourse',
      title: 'Courses',
      noun: 'Course',
      description:
        'Onboarding, compliance, and skills courses, with how often they must be renewed.',
      resource: 'training_courses',
      titleField: 'name',
      defaultSort: 'name',
      searchFields: ['name', 'course_code'],
      allowCreate: true,
      allowEdit: true,
      statusTabs: ['active', 'draft', 'retired'],
      actions: [
        {
          id: 'activate',
          label: 'Activate',
          from: ['draft', 'retired'],
          run: saveStatus('TrainingCourse', 'active'),
          done: 'Course active: it takes enrollments',
        },
        {
          id: 'retire',
          label: 'Retire',
          from: ['active'],
          danger: true,
          confirm: 'A retired course takes no new enrollments. It can be reactivated later.',
          run: saveStatus('TrainingCourse', 'retired'),
          done: 'Course retired',
        },
      ],
      loadStarterTemplates: () => import('./lib/trainingPresets').then((m) => m.COURSE_STARTERS),
      loadPresets: () => import('./lib/trainingPresets').then((m) => m.COURSE_PRESETS),
      fields: [
        {
          key: 'course_code',
          label: 'Code',
          type: 'text',
          required: true,
          column: true,
          placeholder: 'SAF-FIRE',
        },
        {
          key: 'name',
          label: 'Course',
          type: 'text',
          required: true,
          column: true,
          placeholder: 'Fire safety',
        },
        {
          key: 'course_type',
          label: 'Type',
          type: 'enum',
          required: true,
          column: true,
          defaultValue: 'skills',
          options: [
            { value: 'onboarding', label: 'Onboarding' },
            { value: 'compliance', label: 'Compliance' },
            { value: 'skills', label: 'Skills' },
            { value: 'safety', label: 'Safety' },
            { value: 'leadership', label: 'Leadership' },
          ],
        },
        { key: 'duration_hours', label: 'Hours', type: 'number', column: true, placeholder: '2' },
        {
          key: 'renewal_months',
          label: 'Renew every (months)',
          type: 'integer',
          column: true,
          hint: 'Completion expires after this many months. Blank: never.',
          suggestions: RENEWAL_MONTHS_OPTIONS,
        },
        {
          key: 'owner_employee_id',
          label: 'Owner',
          type: 'ref',
          refEntity: 'Employee',
          column: true,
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
          key: 'description',
          label: 'Description',
          type: 'longtext',
          column: false,
          placeholder: 'What people can do after this course.',
        },
      ],
    }),
    defineEntitySurface({
      id: 'enrollments',
      entity: 'TrainingEnrollment',
      title: 'Enrollments',
      noun: 'Enrollment',
      description: 'Courses assigned to employees, with due dates, completion, and expiry.',
      resource: 'training_enrollments',
      titleField: 'employee_id',
      defaultSort: 'due_date',
      allowCreate: true,
      allowEdit: true,
      statusTabs: ['assigned', 'in_progress', 'completed', 'cancelled'],
      actions: [
        {
          id: 'start',
          label: 'Start',
          from: ['assigned'],
          run: callForRecord('startTrainingEnrollment'),
          done: 'Training started',
        },
        {
          id: 'complete',
          label: 'Mark completed',
          from: ['assigned', 'in_progress'],
          confirm:
            'Records completion today. A course that needs renewal expires that many months later.',
          run: callForRecord('completeTrainingEnrollment'),
          done: 'Training completed',
        },
        {
          id: 'cancel',
          label: 'Cancel',
          from: ['assigned', 'in_progress'],
          danger: true,
          confirm: 'The employee no longer has to take this course.',
          run: callForRecord('cancelTrainingEnrollment'),
          done: 'Enrollment cancelled',
        },
      ],
      // The server fixes an enrollment's employee and course.
      loadPresets: () => import('./lib/trainingPresets').then((m) => m.TRAINING_ENROLLMENT_PRESETS),
      fields: [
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
          key: 'course_id',
          form: 'create',
          label: 'Course',
          type: 'ref',
          refEntity: 'TrainingCourse',
          refFilter: { status: 'active' },
          autoSelect: 'sole',
          required: true,
          column: true,
        },
        {
          key: 'enrolled_at',
          editableIn: OPEN_ENROLLMENT,
          label: 'Enrolled on',
          type: 'date',
          column: true,
          defaultFrom: 'today',
        },
        {
          key: 'due_date',
          editableIn: OPEN_ENROLLMENT,
          label: 'Due',
          type: 'date',
          column: true,
        },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          readOnly: true,
          options: [
            { value: 'assigned', label: 'Assigned', tone: 'neutral', selectable: false },
            { value: 'in_progress', label: 'In progress', tone: 'accent', selectable: false },
            { value: 'completed', label: 'Completed', tone: 'good', selectable: false },
            { value: 'cancelled', label: 'Cancelled', tone: 'bad', selectable: false },
          ],
        },
        { key: 'completed_at', label: 'Completed on', type: 'date', column: true, readOnly: true },
        { key: 'expires_at', label: 'Expires on', type: 'date', column: true, readOnly: true },
        { key: 'started_at', label: 'Started on', type: 'date', column: false, readOnly: true },
        { key: 'score', label: 'Score', type: 'number', column: false, readOnly: true },
        {
          key: 'description',
          editableIn: OPEN_ENROLLMENT,
          label: 'Notes',
          type: 'longtext',
          column: false,
          placeholder: 'Needs the course before working alone.',
        },
      ],
    }),
  ],
});
