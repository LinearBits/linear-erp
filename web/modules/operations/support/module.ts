import {
  HelpCircleIcon,
  KanbanSquareIcon,
  LifeBuoyIcon,
  ListOrderedIcon,
  TicketIcon,
} from 'lucide-react';
import { defineEntitySurface } from '@erp/kit/entity';
import { defineModule } from '@linearbits/sdk';
import { supportSurface } from './surfaces/supportSurface';

/**
 * Customer support (linear-erp `domains/support`; backend modules `support`
 * for cases and articles, `tickets` for the help desk, gated per screen).
 * The landing page is the support desk board; the queue lines open work up
 * by priority against its service clock; a ticket opens as a conversation
 * (its `TicketComment` replies and internal notes); the help desk (linear-erp
 * `knowledge/HelpDesk`) searches the articles and opens a request.
 */
export default defineModule({
  id: 'support',
  suite: 'crm-ops',
  title: 'Support',
  description:
    'Help-desk tickets and customer cases, worked to resolution, with the articles that answer common questions.',
  icon: LifeBuoyIcon,
  category: 'Operations',
  order: 60,
  backendModules: ['support', 'tickets'],
  pages: [
    {
      path: '',
      title: 'Support desk',
      permission: 'tickets:view',
      icon: KanbanSquareIcon,
      load: () => import('./pages/SupportDeskPage'),
    },
    {
      path: 'queue',
      title: 'Queue',
      permission: 'tickets:view',
      icon: ListOrderedIcon,
      load: () => import('./pages/QueuePage'),
    },
    {
      path: 'ticket',
      title: 'Ticket',
      icon: TicketIcon,
      permission: 'tickets:view',
      nav: false,
      backendModules: ['tickets'],
      load: () => import('./pages/TicketPage'),
    },
    {
      path: 'help',
      title: 'Help desk',
      icon: HelpCircleIcon,
      load: () => import('./pages/HelpDeskPage'),
    },
  ],
  entities: [
    supportSurface({
      id: 'tickets',
      entity: 'Ticket',
      title: 'Tickets',
      noun: 'Ticket',
      description: 'Help-desk requests from customers and staff, worked from open to closed.',
      resource: 'tickets',
      backendModule: 'tickets',
      numberField: 'ticket_number',
      fns: { escalate: 'escalateTicket', resolve: 'resolveTicket', close: 'closeTicket' },
      recordPage: 'ticket',
    }),
    supportSurface({
      id: 'cases',
      entity: 'SupportCase',
      title: 'Support cases',
      noun: 'Case',
      description:
        'Customer problems that need follow-up: a faulty item, a missed delivery, a billing question.',
      resource: 'supportcases',
      backendModule: 'support',
      numberField: 'case_number',
      fns: {
        escalate: 'escalateSupportCase',
        resolve: 'resolveSupportCase',
        close: 'closeSupportCase',
      },
    }),
    defineEntitySurface({
      id: 'comments',
      entity: 'TicketComment',
      title: 'Ticket comments',
      noun: 'Comment',
      description:
        'Replies and internal notes on tickets. The author is whoever saves the comment.',
      resource: 'ticketcomments',
      titleField: 'ticket_id',
      defaultSort: '-created_at',
      searchFields: ['body'],
      statusTabs: ['active', 'archived'],
      backendModules: ['tickets'],
      allowCreate: true,
      allowEdit: true,
      fields: [
        {
          key: 'ticket_id',
          label: 'Ticket',
          type: 'ref',
          refEntity: 'Ticket',
          required: true,
          column: true,
        },
        { key: 'body', label: 'Comment', type: 'longtext', required: true, column: true },
        { key: 'internal', label: 'Internal note', type: 'boolean', column: true },
        {
          key: 'author_id',
          label: 'Author',
          type: 'ref',
          refEntity: 'User',
          column: true,
          readOnly: true,
        },
        {
          key: 'email_status',
          label: 'Email',
          type: 'enum',
          column: true,
          readOnly: true,
          options: [
            { value: '', label: '—', tone: 'neutral' },
            { value: 'queued', label: 'Sending', tone: 'accent' },
            { value: 'sent', label: 'Sent', tone: 'good' },
            { value: 'failed', label: 'Not delivered', tone: 'bad' },
            { value: 'not_sent', label: 'Not emailed', tone: 'warn' },
          ],
        },
        { key: 'email_to', label: 'Emailed to', type: 'text', column: false, readOnly: true },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          defaultValue: 'active',
          options: [
            { value: 'active', label: 'Active', tone: 'good' },
            { value: 'archived', label: 'Archived', tone: 'neutral' },
          ],
        },
        { key: 'created_at', label: 'Posted', type: 'datetime', column: true, readOnly: true },
      ],
    }),
    defineEntitySurface({
      id: 'articles',
      entity: 'SupportArticle',
      title: 'Help articles',
      noun: 'Article',
      description:
        'Answers to common questions, written once and published for staff and customers.',
      resource: 'supportarticles',
      titleField: 'name',
      defaultSort: '-updated_at',
      searchFields: ['name', 'slug', 'category'],
      statusTabs: ['draft', 'published', 'archived'],
      initialStatus: '',
      backendModules: ['support'],
      allowCreate: true,
      allowEdit: true,
      allowDelete: true,
      fields: [
        { key: 'name', label: 'Title', type: 'text', required: true, column: true },
        { key: 'category', label: 'Category', type: 'text', column: true },
        { key: 'slug', label: 'Slug', type: 'text', column: true, placeholder: 'reset-a-till-pin' },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          required: true,
          column: true,
          defaultValue: 'draft',
          options: [
            { value: 'draft', label: 'Draft', tone: 'neutral' },
            { value: 'published', label: 'Published', tone: 'good' },
            { value: 'archived', label: 'Archived', tone: 'warn' },
          ],
        },
        { key: 'published_at', label: 'Published', type: 'datetime', column: true, readOnly: true },
        { key: 'body', label: 'Article', type: 'longtext', required: true, column: false },
        { key: 'description', label: 'Summary', type: 'longtext', column: false },
      ],
    }),
  ],
});
