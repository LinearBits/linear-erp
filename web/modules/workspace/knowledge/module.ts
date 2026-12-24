import { BookOpenIcon, Code2Icon, PenLineIcon } from 'lucide-react';
import { defineEntitySurface, type ErpActionInput, type ErpRecord } from '@erp/kit/entity';
import { defineModule } from '@linearbits/sdk';
import { saveStatus } from '@erp/components/entityActions';
import { updateEntity } from '@erp-platform/api/client';
import { REVIEW_STATES } from './lib/review';

function review(decision: 'changes_requested' | 'rejected') {
  return (record: ErpRecord, input: ErpActionInput) => {
    const id = typeof record.id === 'string' ? record.id.trim() : '';
    if (!id) throw new Error('This article has no id.');
    return updateEntity('Document', id, {
      approval_status: decision,
      ...(input.reason ? { review_notes: input.reason } : {}),
    });
  };
}

/**
 * Knowledge (linear-erp `domains/knowledge`). Documents belong to the ERP's
 * core `system` module, so this is always on. An article starts as a draft;
 * its author submits it, and another member's approval publishes it. The
 * server records the reviewer. The editor writes Markdown with block buttons
 * and a live preview, and keeps the text each save replaces as a
 * `DocumentVersion`; readers save articles in their browser. Help articles
 * and the help desk live in Support. The API reference reads the routes the
 * backend publishes.
 */
export default defineModule({
  id: 'knowledge',
  suite: 'crm-ops',
  title: 'Knowledge',
  description: 'The team’s knowledge base: articles written, reviewed, and published for everyone.',
  icon: BookOpenIcon,
  category: 'Workspace',
  order: 20,
  backendModules: [],
  pages: [
    {
      path: '',
      title: 'Knowledge base',
      permission: 'documents:view',
      backendModules: ['knowledge'],
      load: () => import('./pages/KnowledgeBasePage'),
    },
    {
      path: 'write',
      title: 'Write an article',
      icon: PenLineIcon,
      permission: 'documents:create',
      backendModules: ['knowledge'],
      load: () => import('./pages/ArticleEditorPage'),
    },
    {
      path: 'api',
      title: 'API reference',
      icon: Code2Icon,
      load: () => import('./pages/ApiReferencePage'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'articles',
      entity: 'Document',
      backendModules: ['knowledge'],
      title: 'Articles',
      noun: 'Article',
      description:
        'Every article, published or not. Submit a draft for review; a reviewer who did not write it approves it.',
      resource: 'documents',
      titleField: 'title',
      defaultSort: '-updated_at',
      searchFields: ['title', 'category'],
      statusField: 'approval_status',
      statusTabs: ['draft', 'pending_review', 'changes_requested', 'approved', 'rejected'],
      recordPage: 'write',
      allowCreate: true,
      allowEdit: true,
      allowDelete: true,
      fields: [
        { key: 'title', label: 'Title', type: 'text', required: true, column: true },
        {
          key: 'category',
          label: 'Category',
          type: 'text',
          column: true,
          placeholder: 'Store operations',
        },
        {
          key: 'approval_status',
          label: 'Review',
          type: 'enum',
          column: true,
          readOnly: true,
          options: REVIEW_STATES,
        },
        {
          key: 'status',
          label: 'Visibility',
          type: 'enum',
          column: true,
          readOnly: true,
          options: [
            { value: 'draft', label: 'Not published', tone: 'neutral' },
            { value: 'scheduled', label: 'Scheduled', tone: 'accent' },
            { value: 'published', label: 'Published', tone: 'good' },
          ],
        },
        { key: 'author_name', label: 'Author', type: 'text', column: true, readOnly: true },
        { key: 'updated_at', label: 'Updated', type: 'datetime', column: true, readOnly: true },
        {
          key: 'is_public',
          label: 'Public',
          type: 'boolean',
          column: false,
          defaultValue: true,
          hint: 'Members who do not manage articles read only public ones.',
        },
        {
          key: 'content',
          label: 'Article',
          type: 'longtext',
          column: false,
          detail: false,
          hint: 'Plain text or Markdown: # for headings, - for lists. Readers see it in the knowledge base.',
        },
        {
          key: 'review_notes',
          label: 'Review notes',
          type: 'longtext',
          column: false,
          readOnly: true,
        },
        { key: 'review_date', label: 'Reviewed', type: 'datetime', column: false, readOnly: true },
      ],
      actions: [
        {
          id: 'submit',
          label: 'Submit for review',
          from: ['', 'draft', 'changes_requested'],
          run: saveStatus('Document', 'pending_review', 'approval_status'),
          done: 'Article sent for review',
        },
        {
          id: 'approve',
          label: 'Approve',
          from: ['pending_review'],
          run: saveStatus('Document', 'approved', 'approval_status'),
          done: 'Article approved and published',
          confirm:
            'Approving publishes the article to the knowledge base. You cannot approve an article you wrote.',
        },
        {
          id: 'changes',
          label: 'Request changes',
          from: ['pending_review'],
          run: review('changes_requested'),
          done: 'Changes requested',
          reason: { label: 'What should change', required: true },
        },
        {
          id: 'reject',
          label: 'Reject',
          from: ['pending_review'],
          run: review('rejected'),
          done: 'Article rejected',
          danger: true,
          reason: { label: 'Why it is rejected' },
        },
      ],
    }),
    defineEntitySurface({
      id: 'bookmarks',
      entity: 'KBBookmark',
      title: 'Saved bookmarks',
      noun: 'Bookmark',
      description: 'Personal and team shortcuts to frequently referenced knowledge base articles.',
      resource: 'kbbookmark',
      backendModules: ['knowledge'],
      titleField: 'document_id',
      defaultSort: '-created_at',
      allowCreate: true,
      allowDelete: true,
      fields: [
        {
          key: 'document_id',
          label: 'Article',
          type: 'ref',
          refEntity: 'Document',
          required: true,
          column: true,
        },
        { key: 'list_id', label: 'List', type: 'text', column: true },
        { key: 'created_at', label: 'Saved at', type: 'datetime', column: true, readOnly: true },
      ],
    }),
  ],
});
