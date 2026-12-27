import type { ErpFormPreset } from '@erp/kit/entity';

export const GOAL_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'sales-target',
    label: 'Sales target for the quarter',
    category: 'Sales and service',
    description: 'Enter the target amount.',
    values: {
      name: 'Reach the sales target for {{@quarter}}',
      metric: 'Sales this quarter',
      due_date: '@quarterEnd',
      status: 'active',
      description:
        'How we measure it: paid invoices and till sales.\nWhat helps: weekly review of open quotes.',
    },
  },
  {
    id: 'customer-rating',
    label: 'Better customer ratings',
    category: 'Sales and service',
    description: 'Measured by reviews or a short survey.',
    values: {
      name: 'Raise our customer rating',
      metric: 'Average rating',
      due_date: '@quarterEnd',
      status: 'active',
      description: 'Where we are now:\nWhat customers complain about most:\nFirst change to try:',
    },
  },
  {
    id: 'reply-time',
    label: 'Answer customers faster',
    category: 'Sales and service',
    description: 'Enter the target in hours.',
    values: {
      name: 'Answer every customer within a day',
      metric: 'Hours to first reply',
      due_date: '@today+90d',
      status: 'active',
      description: 'Counts emails, messages and calls returned.',
    },
  },
  {
    id: 'on-time',
    label: 'Deliver on time',
    category: 'Operations',
    description: 'Percent of orders delivered on the promised day.',
    values: {
      name: 'Deliver on the promised day',
      metric: 'Orders on time (%)',
      due_date: '@quarterEnd',
      status: 'active',
      description: 'Reasons for late orders last month:\nWhat we change:',
    },
  },
  {
    id: 'stock-accuracy',
    label: 'Accurate stock counts',
    category: 'Operations',
    description: 'Percent of items that match when counted.',
    values: {
      name: 'Make stock counts match',
      metric: 'Items that match (%)',
      due_date: '@quarterEnd',
      status: 'active',
      description: 'Count one shelf every day and fix differences the same day.',
    },
  },
  {
    id: 'waste',
    label: 'Waste less',
    category: 'Operations',
    description: 'Enter the most you accept in a month.',
    values: {
      name: 'Cut waste',
      metric: 'Value written off each month',
      due_date: '@quarterEnd',
      status: 'active',
      description: 'Top three items we throw away:\nWhat we change in ordering:',
    },
  },
  {
    id: 'new-hire-90',
    label: 'First 90 days in the job',
    category: 'Growing in the job',
    description: 'For someone new.',
    values: {
      name: 'Settle into the job in 90 days',
      due_date: '@today+90d',
      status: 'active',
      description:
        'By day 30: knows the tools and the team.\nBy day 60: does the daily work alone.\nBy day 90: owns one improvement.',
    },
  },
  {
    id: 'learn-skill',
    label: 'Learn a new skill',
    category: 'Growing in the job',
    description: 'A course, then use it at work.',
    values: {
      name: 'Learn and use a new skill',
      metric: 'Course finished and used at work',
      due_date: '@today+6m',
      status: 'draft',
      description: 'Skill:\nCourse or mentor:\nWhere they will use it:',
    },
  },
  {
    id: 'lead-project',
    label: 'Lead a small project',
    category: 'Growing in the job',
    description: 'For someone ready for more.',
    values: {
      name: 'Lead a project from start to finish',
      due_date: '@quarterEnd+3m',
      status: 'draft',
      description: 'Project:\nWho is on it:\nHow we know it worked:',
    },
  },
];

export const REVIEW_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'quarterly-checkin',
    label: 'Quarterly check-in',
    category: 'Regular',
    description: 'Short: goals, wins and what comes next.',
    values: {
      review_period_start: '@quarterStart',
      review_period_end: '@today',
      review_date: '@today',
      description:
        'Goals this quarter and where they stand:\n\nWhat went well:\n\nWhat got in the way:\n\nFocus for next quarter:',
    },
  },
  {
    id: 'mid-year-review',
    label: 'Mid-year review',
    category: 'Regular',
    description: 'January to now, with a plan for the rest of the year.',
    values: {
      review_period_start: '@yearStart',
      review_period_end: '@today',
      review_date: '@today',
      description:
        'Results so far:\n\nStrengths, with an example of each:\n\nOne thing to work on:\n\nGoals to keep, change or drop:',
    },
  },
  {
    id: 'annual-review',
    label: 'Yearly review',
    category: 'Regular',
    description: 'The full year: results, skills and next steps.',
    values: {
      review_period_start: '@yearStart',
      review_period_end: '@yearEnd',
      review_date: '@today',
      description:
        'Main results of the year:\n\nHow they work with others:\n\nSkills gained:\n\nWhat to improve, and how we will help:\n\nWhere they want to be in a year:',
    },
  },
  {
    id: 'probation-90d',
    label: 'End of probation',
    category: 'At a turning point',
    description: 'The first three months, and the decision.',
    values: {
      review_period_start: '@today-3m',
      review_period_end: '@today',
      review_date: '@today',
      description:
        'Does the daily work alone:\n\nWorks well with the team:\n\nTraining still needed:\n\nDecision (confirm, extend or end) and why:',
    },
  },
  {
    id: 'return-from-leave',
    label: 'Back from a long leave',
    category: 'At a turning point',
    description: 'A calm restart after leave.',
    values: {
      review_period_start: '@today-1m',
      review_period_end: '@today',
      review_date: '@today',
      description:
        'What changed while they were away:\n\nWorkload that fits now:\n\nHelp they asked for:\n\nNext check-in:',
    },
  },
  {
    id: 'improvement-plan',
    label: 'Improvement plan',
    category: 'At a turning point',
    description: 'Clear facts, clear help and a date.',
    values: {
      review_period_start: '@today-3m',
      review_period_end: '@today',
      review_date: '@today',
      description:
        'What is not working, with dates and examples:\n\nWhat good looks like:\n\nHelp we will give:\n\nHow and when we check again:',
    },
  },
];
