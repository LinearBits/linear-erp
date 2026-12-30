import { useMemo, useRef, useState, type FormEvent } from 'react';
import { flushSync } from 'react-dom';
import { Link } from 'react-router-dom';
import { BookOpenIcon, HelpCircleIcon, LifeBuoyIcon, SendIcon } from 'lucide-react';
import {
  announce,
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  INPUT_CLS,
  Notice,
  TextArea,
  TextInput,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { createEntity, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { useQueryText } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { SearchField } from '@erp/components/HubParts';
import { ErpColumns, ErpSection, ErpStack } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  REQUEST_PRIORITIES,
  requestPayload,
  requestTarget,
  searchTerms,
  type RequestPriority,
} from '../lib/helpDesk';
import { errorText, textOf } from '../lib/records';
import { backendOn, supportRecordPath } from '../lib/supportBoard';
import { HitList, hitOf } from '../components/HitList';

const RESULTS = 8;

/**
 * `/erp/support/help`: the help desk (linear-erp `HelpDesk`) — search the
 * knowledge base and the help articles, and when they do not answer it, open
 * a ticket (or a case) for the team.
 */
export default function HelpDeskPage() {
  const can = useErpCan();
  const enabled = useErpBootstrap().data?.enabledModules;
  const searchRef = useRef<HTMLInputElement>(null);
  const subjectRef = useRef<HTMLInputElement>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const submitting = useRef(false);
  const [query, setQuery, appliedQuery] = useQueryText('q');
  const q = searchTerms(appliedQuery);
  const [subject, setSubject] = useState('');
  const [details, setDetails] = useState('');
  const [priority, setPriority] = useState<RequestPriority>('normal');
  const [busy, setBusy] = useState(false);
  const [scope, setScope] = useState('');
  const [limit, setLimit] = useState(RESULTS);
  const [subjectError, setSubjectError] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  const [opened, setOpened] = useState<{ id: string; number: string } | null>(null);
  useUnsavedChanges(subject.trim() !== '' || details.trim() !== '' || priority !== 'normal');

  const target = requestTarget(enabled, (p) => can(p));
  // Whoever may open a request may not read the list it lands in.
  const readsTarget = target !== null && can(`${target.resource}:view`);
  const knowledgeOn = backendOn(enabled, 'knowledge') || backendOn(enabled, 'knowledge_management');
  const canReadDocs = can('documents:view') && knowledgeOn;
  const canReadArticles = can('supportarticles:view') && backendOn(enabled, 'support');
  const readsDocs = canReadDocs && (!canReadArticles || scope !== 'articles');
  const managesDocs = can('documents:edit') && knowledgeOn;
  const readsArticles = canReadArticles && (!canReadDocs || scope !== 'docs');
  const writesArticles = can('supportarticles:create') && backendOn(enabled, 'support');

  const docs = useReviewResource(
    readsDocs ? `entity:Document:helpdesk:${managesDocs}:${limit}:${q}` : null,
    (signal) =>
      listEntities('Document', {
        size: limit,
        q,
        sort: '-updated_at',
        searchFields: ['title', 'category'],
        filter: managesDocs ? { status: 'published' } : { status: 'published', is_public: true },
        fields: ['id', 'title', 'category', 'updated_at'],
        signal,
      }),
  );
  const articles = useReviewResource(
    readsArticles ? `entity:SupportArticle:helpdesk:${limit}:${q}` : null,
    (signal) =>
      listEntities('SupportArticle', {
        size: limit,
        q,
        sort: '-updated_at',
        searchFields: ['name', 'category', 'slug'],
        filter: { status: 'published' },
        fields: ['id', 'name', 'category', 'updated_at'],
        signal,
      }),
  );

  const docHits = useMemo(
    () =>
      (docs.data?.items ?? []).map((r) =>
        hitOf(
          r,
          'title',
          `${erpModulePath('knowledge')}?article=${encodeURIComponent(String(r.id))}`,
        ),
      ),
    [docs.data],
  );
  const articleHits = useMemo(
    () =>
      (articles.data?.items ?? []).map((r) =>
        hitOf(
          r,
          'name',
          `${erpModulePath('support', 'articles')}?record=${encodeURIComponent(String(r.id))}`,
        ),
      ),
    [articles.data],
  );
  const resetSearch = () => setQuery('');
  const clearSearch = () => {
    resetSearch();
    searchRef.current?.focus();
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!target || submitting.current) return;
    const built = requestPayload({ subject, details, priority });
    if ('error' in built) {
      flushSync(() => setSubjectError(built.error));
      focusFirstInvalid(formRef.current);
      return;
    }
    submitting.current = true;
    setBusy(true);
    setSubjectError(null);
    setFormError(null);
    try {
      const record = await createEntity(target.entity, built.payload);
      invalidateErpResources(`entity:${target.entity}:`);
      const number = textOf(record, target.numberField);
      setOpened({ id: String(record.id ?? ''), number });
      announce(number ? `${number} is open` : 'Your request is open');
      setSubject('');
      setDetails('');
      setPriority('normal');
    } catch (err) {
      setFormError(errorText(err, 'Could not send the request.'));
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  };

  const nothingFound =
    q !== '' &&
    !docs.error &&
    !docs.lastError &&
    !articles.error &&
    !articles.lastError &&
    !docs.loading &&
    !articles.loading &&
    docHits.length === 0 &&
    articleHits.length === 0;

  return (
    <ErpPage
      size="default"
      icon={HelpCircleIcon}
      eyebrow="Support"
      title="Help desk"
      description="Look for the answer first. If it is not written down yet, ask the team."
    >
      <ErpStack>
        <section
          aria-label="Search for help"
          className="rounded-[var(--radius)] border border-border-default bg-surface-100 p-4"
        >
          <label className="block">
            <span className={cn(chromeText.sm, 'mb-1.5 block font-semibold text-ink')}>
              What do you need help with?
            </span>
            <SearchField
              inputRef={searchRef}
              value={query}
              onChange={setQuery}
              onClear={resetSearch}
              label="What do you need help with?"
              placeholder="e.g. reset a till PIN, refund a gift card"
              size="lg"
              autoFocus
              slashFocus
            />
          </label>
          <div className="mt-2 flex flex-wrap gap-2">
            {canReadDocs && canReadArticles && (
              <select
                aria-label="Search source"
                className={cn(INPUT_CLS, 'erp-select max-w-full')}
                value={scope}
                onChange={(event) => setScope(event.target.value)}
              >
                <option value="">All sources</option>
                <option value="docs">Knowledge base</option>
                <option value="articles">Help articles</option>
              </select>
            )}
            {(canReadDocs || canReadArticles) && (
              <select
                aria-label="Results per source"
                className={cn(INPUT_CLS, 'erp-select max-w-full')}
                value={limit}
                onChange={(event) => setLimit(Number(event.target.value))}
              >
                <option value={RESULTS}>8 per source</option>
                <option value={24}>24 per source</option>
                <option value={50}>50 per source</option>
              </select>
            )}
          </div>
          <div aria-live="polite">
            {nothingFound && (
              <p className={cn(chromeText.xs, 'mt-2 text-ink2')}>
                Nothing written matches.{' '}
                {target && (
                  <button
                    tabIndex={0}
                    type="button"
                    className={cn(
                      focusRing,
                      'font-medium text-[var(--eh-ink,var(--accent))] underline',
                    )}
                    onClick={() => {
                      if (!subject.trim()) setSubject(query.trim());
                      subjectRef.current?.focus();
                    }}
                  >
                    Ask the team instead
                  </button>
                )}
              </p>
            )}
          </div>
        </section>

        <ErpColumns template="minmax(0, 1fr) minmax(18rem, 22rem)">
          <ErpStack className="min-w-0">
            {readsDocs && (
              <ErpSection
                id="knowledge-base"
                title={q ? 'Knowledge base' : 'Latest in the knowledge base'}
                icon={BookOpenIcon}
                count={docs.data?.total}
                resetKeys={[q]}
              >
                <HitList
                  label="Knowledge base"
                  hits={docHits}
                  loading={docs.loading}
                  error={docs.lastError ?? docs.error}
                  onRetry={docs.reload}
                  query={q}
                  onClear={clearSearch}
                  empty="Nothing published yet."
                />
              </ErpSection>
            )}
            {readsArticles && (
              <ErpSection
                id="help-articles"
                title={q ? 'Help articles' : 'Latest help articles'}
                icon={LifeBuoyIcon}
                count={articles.data?.total}
                resetKeys={[q]}
              >
                <HitList
                  label="Help articles"
                  hits={articleHits}
                  loading={articles.loading}
                  error={articles.lastError ?? articles.error}
                  onRetry={articles.reload}
                  query={q}
                  onClear={clearSearch}
                  empty="No help articles published yet."
                  emptyAction={
                    !q && writesArticles ? (
                      <ButtonLink
                        to={`${erpModulePath('support', 'articles')}?new=1`}
                        variant="ghost"
                      >
                        Write an article
                      </ButtonLink>
                    ) : undefined
                  }
                />
              </ErpSection>
            )}
            {!readsDocs && !readsArticles && (
              <Notice
                title="No articles to search"
                description="You cannot read the knowledge base in this workspace. Ask the team below."
              />
            )}
          </ErpStack>

          <ErpSection
            id="ask-the-team"
            title={target ? `Ask the team · new ${target.noun.toLowerCase()}` : 'Ask the team'}
            icon={SendIcon}
            collapsible={false}
            padded
          >
            {opened && (
              <Notice
                className="mb-3"
                badge="Sent"
                badgeTone="success"
                title={opened.number ? `${opened.number} is open` : 'Your request is open'}
                description="The team will pick it up from the support desk."
                {...(target && readsTarget && opened.id
                  ? {
                      actions: (
                        <Link
                          to={supportRecordPath(target, opened.id)}
                          className={cn(
                            chromeText.sm,
                            focusRing,
                            'font-medium text-[var(--eh-ink,var(--accent))] hover:underline',
                          )}
                        >
                          Open it
                        </Link>
                      ),
                    }
                  : {})}
              />
            )}
            {!target ? (
              <p className={cn(chromeText.sm, 'text-ink3')}>
                You cannot open support requests in this workspace.
              </p>
            ) : (
              <form
                ref={formRef}
                className="flex flex-col gap-3"
                onSubmit={(e) => void submit(e)}
                noValidate
                inert={busy}
              >
                {formError && <ErpFormError>{formError}</ErpFormError>}
                <Field label="Subject" required error={subjectError ?? undefined}>
                  <TextInput
                    ref={subjectRef}
                    value={subject}
                    maxLength={200}
                    required
                    onChange={(e) => {
                      setSubject(e.target.value);
                      setSubjectError(null);
                    }}
                  />
                </Field>
                <Field
                  label="Details"
                  hint="What happened, what you expected, any order or receipt number."
                >
                  <TextArea value={details} rows={5} onChange={(e) => setDetails(e.target.value)} />
                </Field>
                {query.trim() && !details.includes(query.trim()) && (
                  <Btn
                    type="button"
                    variant="quiet"
                    size="xs"
                    onClick={() =>
                      setDetails((current) => [current, query.trim()].filter(Boolean).join('\n'))
                    }
                  >
                    Add search to details
                  </Btn>
                )}
                <Field label="Priority">
                  <select
                    className={cn(INPUT_CLS, 'erp-select')}
                    value={priority}
                    onChange={(e) =>
                      setPriority(
                        REQUEST_PRIORITIES.find((p) => p.value === e.target.value)?.value ??
                          'normal',
                      )
                    }
                  >
                    {REQUEST_PRIORITIES.map((p) => (
                      <option key={p.value} value={p.value}>
                        {p.label}
                      </option>
                    ))}
                  </select>
                </Field>
                <Btn
                  type="submit"
                  variant="primary"
                  loading={busy}
                  icon={<SendIcon className="size-3.5" />}
                >
                  {busy ? 'Sending…' : 'Send request'}
                </Btn>
              </form>
            )}
          </ErpSection>
        </ErpColumns>
      </ErpStack>
    </ErpPage>
  );
}
