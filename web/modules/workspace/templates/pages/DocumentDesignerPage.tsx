import { useEffect, useMemo, useRef, useState } from 'react';
import { FileCode2Icon, SaveIcon } from 'lucide-react';
import { Btn, cn, Field, INPUT_CLS, TextInput, useToast } from '@linearbits/sdk/ui';
import { createEntity, getEntity, listEntities, updateEntity } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { collectPages } from '@erp/kit/collectPages';
import { matchTerms } from '@erp/kit/termSearch';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { SearchField } from '@erp/components/HubParts';
import { useReviewResource } from '@erp/components/useReviewResource';
import { ErpColumns, ErpStack, ErpSwitch, SplitView } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { DOCUMENT_KINDS, isDocumentKind, kindLabel, type DocumentKind } from '../lib/catalog';
import { errorText, loadCopySource, loadPartials } from '../lib/requests';
import { insertAt, templateProblems } from '../lib/sampleData';
import { DesignerPreview, PREVIEW_WIDTHS, type PreviewWidth } from '../components/DesignerPreview';
import { MarkupEditor } from '../components/MarkupEditor';
import { PartialForm } from '../components/PartialForm';
import { SampleDataPanel } from '../components/SampleDataPanel';
import { useLivePreview } from '../hooks/useLivePreview';

const STARTER = `{{> document_styles}}
{{> company_header}}
<h1>{{document.title}} {{document.number}}</h1>
<p>{{document.party_label}}: {{party.name}} · {{formatDate document.date "long"}}</p>
{{> line_items_table}}
{{> document_totals}}
{{> company_footer}}`;

const NEW_NAME = 'New layout';
const WIDTH_VALUES: readonly PreviewWidth[] = PREVIEW_WIDTHS.map((w) => w.value);

/** What the editor last opened or saved, to tell edits from untouched layouts. */
interface Snapshot {
  readonly name: string;
  readonly category: DocumentKind;
  readonly content: string;
}

function versionOf(row: Readonly<Record<string, unknown>>): string | undefined {
  const at = row['updated_at'];
  return typeof at === 'string' ? at : undefined;
}

function templateOption(t: Readonly<Record<string, unknown>>): string {
  return [
    String(t['name'] ?? t['id']),
    kindLabel(String(t['category'] ?? '')),
    t['is_default'] === true ? 'default' : '',
  ]
    .filter(Boolean)
    .join(' · ');
}

/**
 * `/erp/templates/designer`: write a document layout and see it rendered
 * against the server's sample document as you type (`POST /templates/preview`,
 * the same engine and partials real documents print with). The data panel
 * lists every field the sample holds and inserts it at the caret; references
 * the data does not have are flagged before saving. `?template=<id>` opens a
 * saved template, `?kind=` picks the document type, `?from=` starts an unsaved
 * copy of the standard layout, a starter, or a saved template. ⌘/Ctrl+S saves; opening another layout or leaving
 * the tab over unsaved edits asks first.
 */
export default function DocumentDesignerPage() {
  const toast = useToast();
  const can = useErpCan();
  const [templateId, setTemplateParam] = useQueryParam('template', '');
  // Saving an open layout updates it and a new one is created; partials are written with update rights.
  const canEdit = templateId ? can('templates:update') : can('templates:create');
  const canEditPartials = can('templates:update');
  const [kindParam] = useQueryParam('kind', '');
  const [fromParam] = useQueryParam('from', '');
  const [query, setQuery] = useState('');
  const textRef = useRef<HTMLTextAreaElement>(null);
  const armSaved = useFocusRescue(textRef);

  const templates = useReviewResource('templates:designer:list', (signal) =>
    collectPages(
      (page, size) =>
        listEntities('Template', {
          page,
          size,
          sort: '-updated_at',
          fields: ['id', 'name', 'category', 'is_default', 'updated_at'],
          signal,
        }),
      { size: 100 },
    ),
  );
  const partials = useErpResource('templates:designer:partials', loadPartials);
  const loaded = useReviewResource(
    templateId ? `templates:designer:one:${templateId}` : null,
    (signal) => getEntity('Template', templateId, signal),
  );

  const [name, setName] = useState(NEW_NAME);
  const [category, setCategory] = useState<DocumentKind>(() =>
    isDocumentKind(kindParam) ? kindParam : 'invoice',
  );
  const [content, setContent] = useState(STARTER);
  const contentRef = useRef(content);
  contentRef.current = content;
  const [base, setBase] = useState<Snapshot>(() => ({ name, category, content }));
  const [live, setLive] = useScreenPref<boolean>('livePreview', true);
  const [width, setWidth] = useViewMode<PreviewWidth>(WIDTH_VALUES, 'page', 'previewWidth');
  const [loadedFor, setLoadedFor] = useState('');
  // The saved version the editor holds: a save names it, so it never replaces a newer one.
  const [version, setVersion] = useState<string>();
  const ready = !templateId || (loadedFor === templateId && loaded.data !== undefined);
  const edited =
    ready && (name !== base.name || category !== base.category || content !== base.content);
  const [preview, renderNow] = useLivePreview(ready ? content : '', category, live && ready);
  const [busy, setBusy] = useState(false);
  const saving = useRef(false);
  const matches = matchTerms(query);
  const choices = (templates.data?.items ?? []).filter(
    (row) => row.id === templateId || matches(templateOption(row)),
  );

  // Open a saved template once its full record (with the markup) arrives. The
  // first answer can be a remembered copy: a newer one replaces it until
  // something is typed. A re-read after saving leaves the editor alone.
  useEffect(() => {
    if (!templateId) {
      if (loadedFor) setLoadedFor('');
      if (version !== undefined) setVersion(undefined);
      return;
    }
    const row = loaded.data;
    if (!row) return;
    const newer = Date.parse(versionOf(row) ?? '') > Date.parse(version ?? '');
    if (loadedFor === templateId && (edited || !newer)) return;
    const opened: Snapshot = {
      name: String(row['name'] ?? 'Template'),
      category: isDocumentKind(row['category']) ? row['category'] : category,
      content: String(row['content'] ?? ''),
    };
    setName(opened.name);
    setCategory(opened.category);
    setContent(opened.content);
    setBase(opened);
    setVersion(versionOf(row));
    setLoadedFor(templateId);
  }, [loaded.data, templateId, loadedFor, category, version, edited]);

  // `?from=`: start from a copy, unless typing or another template got there first.
  const copyOf = templateId ? '' : fromParam;
  const sourceQuery = useReviewResource(
    copyOf ? `templates:copy-source:${copyOf}` : null,
    (signal) => loadCopySource(copyOf, signal),
  );
  useEffect(() => {
    const source = sourceQuery.data;
    if (!copyOf || !source?.content || contentRef.current !== STARTER) return;
    setContent(source.content);
    if (source.category) setCategory(source.category);
    setName((current) => (current === NEW_NAME ? source.name : current));
    setBase((b) => ({
      category: source.category ?? b.category,
      content: source.content,
      name: b.name === NEW_NAME ? source.name : b.name,
    }));
  }, [copyOf, sourceQuery.data]);

  const partialNames = useMemo(() => (partials.data ?? []).map((p) => p.name), [partials.data]);
  const problems = useMemo(() => templateProblems(content, partialNames), [content, partialNames]);
  const dirty = edited || (!templateId && content !== STARTER);
  const canSave =
    ready &&
    dirty &&
    !!name.trim() &&
    !!content.trim() &&
    canEdit &&
    !loaded.loading &&
    !loaded.error &&
    !loaded.lastError;
  const { guard, prompt } = useUnsavedChanges(canEdit && edited, {
    title: 'Discard your changes?',
    body: 'This layout has changes that are not saved. Opening another one replaces them.',
  });

  const insert = (token: string) => {
    const el = textRef.current;
    const start = el?.selectionStart ?? content.length;
    const end = el?.selectionEnd ?? content.length;
    const next = insertAt(content, start, end, token);
    setContent(next.text);
    window.requestAnimationFrame(() => {
      el?.focus();
      el?.setSelectionRange(next.caret, next.caret);
    });
  };

  const save = async () => {
    if (saving.current || !canSave) return;
    saving.current = true;
    setBusy(true);
    try {
      const payload = { name: name.trim(), category, content };
      if (templateId) {
        setVersion(versionOf(await updateEntity('Template', templateId, payload, version)));
        toast.push(`${name.trim()} saved`, 'success');
      } else {
        const created = await createEntity('Template', { ...payload, is_active: true });
        const id = String(created.id ?? '');
        if (id) {
          setTemplateParam(id, { resets: ['from'] });
          setVersion(versionOf(created));
          setLoadedFor(id);
        }
        toast.push(`${name.trim()} created`, 'success');
      }
      armSaved(textRef);
      setBase({ name, category, content });
      invalidateErpResources('entity:Template');
      invalidateErpResources('templates:');
    } catch (err) {
      const outdated = err instanceof ErpApiError && err.status === 412;
      if (outdated) invalidateErpResources('templates:');
      toast.push(
        outdated
          ? 'Someone saved this layout since you opened it. Copy your markup, open the layout again and apply your change.'
          : errorText(err, 'Could not save the template.'),
        'error',
      );
    } finally {
      saving.current = false;
      setBusy(false);
    }
  };

  const saveRef = useRef(save);
  saveRef.current = save;
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 's') {
        event.preventDefault();
        void saveRef.current();
      }
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, []);

  const open = (id: string) => {
    setTemplateParam(id || null, { resets: ['from'] });
    setLoadedFor(id ? '' : templateId);
    if (!id) {
      setName(NEW_NAME);
      setContent(STARTER);
      setBase({ name: NEW_NAME, category, content: STARTER });
    }
  };

  const choose = (id: string) => {
    if (id === templateId || saving.current) return;
    guard(() => open(id));
  };
  const copyLayout = () => {
    if (!ready || saving.current || !can('templates:create')) return;
    setTemplateParam(null, { resets: ['from'] });
    setLoadedFor(templateId);
    setName(`${name.trim() || NEW_NAME} (copy)`);
    setBase({ name: NEW_NAME, category, content: STARTER });
  };

  return (
    <ErpPage
      size="full"
      icon={FileCode2Icon}
      eyebrow="Templates"
      title="Document designer"
      description="Write a print layout and see it filled with sample data as you type."
      actions={
        <>
          <ErpSwitch label="Live preview" checked={live} onChange={setLive} />
          {!live && (
            <Btn variant="ghost" disabled={preview.busy || !ready} onClick={renderNow}>
              Render
            </Btn>
          )}
          {templateId && ready && can('templates:create') && (
            <Btn variant="quiet" disabled={busy} onClick={copyLayout}>
              Copy layout
            </Btn>
          )}
          {canEdit && (
            <Btn
              variant="primary"
              loading={busy}
              disabled={!canSave}
              icon={<SaveIcon className="size-3.5" />}
              onClick={() => void save()}
              title="Save (⌘S)"
              aria-keyshortcuts="Meta+S Control+S"
            >
              {dirty || !templateId ? 'Save' : 'Saved'}
            </Btn>
          )}
        </>
      }
    >
      <ErpStack>
        <div className="grid gap-[var(--erp-gap,0.5rem)] sm:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)_minmax(0,0.8fr)]">
          <div className="flex min-w-0 flex-col gap-2">
            <SearchField
              label="Find a template"
              value={query}
              onChange={setQuery}
              placeholder="Name or document type"
            />
            <Field label="Template" dense>
              <select
                className={cn(INPUT_CLS, 'erp-select')}
                value={templateId}
                disabled={busy}
                onChange={(e) => choose(e.target.value)}
              >
                <option value="">{NEW_NAME}</option>
                {choices.map((t) => (
                  <option key={String(t.id)} value={String(t.id)}>
                    {templateOption(t)}
                  </option>
                ))}
              </select>
            </Field>
            {query.trim() && choices.length === 0 && <p role="status">No matching templates.</p>}
            {templates.data?.truncated && (
              <p role="status">
                Only the latest {templates.data.items.length} templates are listed.
              </p>
            )}
          </div>
          <Field
            label="Name"
            dense
            required={canEdit}
            error={canEdit && !name.trim() ? 'Give the layout a name to save it.' : undefined}
          >
            <TextInput
              value={name}
              autoComplete="off"
              readOnly={!canEdit || !ready}
              onChange={(e) => setName(e.target.value)}
            />
          </Field>
          <Field label="Document" dense>
            <select
              className={cn(INPUT_CLS, 'erp-select')}
              value={category}
              disabled={!canEdit || !ready}
              onChange={(e) => isDocumentKind(e.target.value) && setCategory(e.target.value)}
            >
              {DOCUMENT_KINDS.map((k) => (
                <option key={k.value} value={k.value}>
                  {k.label}
                </option>
              ))}
            </select>
          </Field>
        </div>
        {loaded.error && ready && (
          <LoadFailed quiet what="this template" error={loaded.error} onRetry={loaded.reload} />
        )}
        {copyOf && sourceQuery.error && (
          <LoadFailed
            quiet
            what="the layout to copy"
            error={errorText(sourceQuery.error, 'The server did not answer.')}
            onRetry={() => sourceQuery.reload()}
          />
        )}
        {templates.error && (
          <LoadFailed
            quiet
            what="your templates"
            error={templates.error}
            onRetry={templates.reload}
          />
        )}
        {partials.error && (
          <LoadFailed quiet what="the partials" error={partials.error} onRetry={partials.reload} />
        )}

        <SplitView
          inspectorTitle="Sample data"
          prefKey="sampleData"
          width="16rem"
          inspector={
            <SampleDataPanel
              partialNames={partialNames}
              canEdit={canEdit && ready}
              onInsert={insert}
            />
          }
        >
          <ErpColumns from="xl" align="stretch">
            <MarkupEditor
              textRef={textRef}
              content={content}
              onChange={setContent}
              canEdit={canEdit && ready}
              problems={problems}
              loading={!ready && !loaded.error}
              failed={
                !ready && loaded.error ? { error: loaded.error, onRetry: loaded.reload } : null
              }
            />
            <DesignerPreview
              preview={preview}
              live={live}
              width={width}
              onWidth={setWidth}
              onRender={renderNow}
            />
          </ErpColumns>
        </SplitView>

        {canEditPartials && <PartialForm count={partialNames.length} />}
      </ErpStack>
      {prompt}
    </ErpPage>
  );
}
