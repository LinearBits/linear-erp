import { useNavigate } from 'react-router-dom';
import { CopyIcon, FileCode2Icon, LayoutTemplateIcon } from 'lucide-react';
import { useMemo, useRef, useState } from 'react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  INPUT_CLS,
  SkeletonText,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf } from '@erp/kit/format';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { LoadFailed as LoadFailedLine } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { designerPath, loadStandardLayout } from '../lib/requests';
import { DOCUMENT_KINDS, isDocumentKind, kindLabel, type DocumentKind } from '../lib/catalog';
import { PreviewSheet } from '../components/PreviewSheet';

/**
 * `/erp/templates/standard`: the built-in layout (GET /templates/standard),
 * shown as source so a new template can start from it.
 */
export default function StandardLayoutPage() {
  const toast = useToast();
  const navigate = useNavigate();
  const canCreate = useErpCan()('templates:create');
  const layout = useReviewResource('templates:standard', loadStandardLayout);
  const [wrap, setWrap] = useScreenPref<boolean>('wrap', false);
  const [query, setQuery] = useState('');
  const [match, setMatch] = useState(0);
  const [kind, setKind] = useState<DocumentKind>('invoice');
  const [preview, setPreview] = useState(false);
  const source = useRef<HTMLPreElement>(null);
  const content = layout.data ?? '';
  const lines = useMemo(() => (content ? content.split('\n') : []), [content]);
  const term = query.trim().toLowerCase();
  const hits = useMemo(
    () =>
      term
        ? lines.flatMap((line, index) => (line.toLowerCase().includes(term) ? [index] : []))
        : [],
    [lines, term],
  );
  const active = hits[match] ?? hits[0];
  const error = layout.lastError ?? layout.error;
  const ready = !!content && !error && !layout.loading;
  const jump = (step: number) => {
    if (!hits.length) return;
    const next = (match + step + hits.length) % hits.length;
    setMatch(next);
    source.current
      ?.querySelector(`[data-line="${hits[next]}"]`)
      ?.scrollIntoView({ block: 'center' });
  };

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(content);
      toast.push('Standard layout copied', 'success');
    } catch {
      toast.push('Could not copy. Select the markup and copy it instead.', 'error');
    }
  };

  return (
    <ErpPage
      size="default"
      icon={FileCode2Icon}
      eyebrow="Templates"
      title="Standard layout"
      description="What documents print with when the company has no template of its own. Copy it into a new template to change it."
      actions={
        <>
          <RefreshButton
            loading={layout.loading}
            onClick={layout.reload}
            updatedAt={layout.updatedAt}
          />
          <Btn
            variant="ghost"
            icon={<LayoutTemplateIcon className="size-3.5" />}
            onClick={() => void navigate(erpModulePath('templates', 'documents'))}
          >
            Document templates
          </Btn>
          <Btn
            variant="primary"
            icon={<CopyIcon className="size-3.5" />}
            disabled={!ready}
            onClick={() => void copy()}
          >
            Copy markup
          </Btn>
        </>
      }
    >
      <ErpStack>
        {error && !layout.data ? (
          <LoadFailed
            title="Could not load the standard layout"
            error={error}
            onRetry={layout.reload}
          />
        ) : (
          <ErpSection
            title="Handlebars markup"
            description={layout.data ? countOf(lines.length, 'line') : undefined}
            landmark
            actions={<ErpSwitch label="Wrap long lines" checked={wrap} onChange={setWrap} />}
          >
            {error && (
              <LoadFailedLine
                quiet
                what="the standard layout"
                error={error}
                onRetry={layout.reload}
                className="m-[var(--erp-panel-pad,0.75rem)] mb-0"
              />
            )}
            {layout.loading && !layout.data ? (
              <div className="p-[var(--erp-panel-pad,0.75rem)]" aria-busy="true">
                <SkeletonText lines={8} />
              </div>
            ) : !content ? (
              <EmptyState
                icon={<FileCode2Icon />}
                title="The server returned no standard layout."
                action={
                  <Btn variant="ghost" onClick={layout.reload}>
                    Look again
                  </Btn>
                }
              />
            ) : (
              <>
                <ErpToolbar
                  label="Layout tools"
                  start={
                    <>
                      <SearchField
                        label="Find in standard layout"
                        value={query}
                        onChange={(value) => {
                          setQuery(value);
                          setMatch(0);
                        }}
                      />
                      {term && (
                        <>
                          <span className={cn(chromeText.xs, 'text-ink3')} aria-live="polite">
                            {active === undefined
                              ? 'No matching lines'
                              : `Line ${active + 1} · ${countOf(hits.length, 'matching line')}`}
                          </span>
                          <Btn
                            size="xs"
                            variant="quiet"
                            disabled={!hits.length}
                            onClick={() => jump(-1)}
                          >
                            Previous match
                          </Btn>
                          <Btn
                            size="xs"
                            variant="quiet"
                            disabled={!hits.length}
                            onClick={() => jump(1)}
                          >
                            Next match
                          </Btn>
                        </>
                      )}
                    </>
                  }
                  end={
                    <>
                      <select
                        aria-label="Document type"
                        className={cn(INPUT_CLS, 'w-auto')}
                        value={kind}
                        onChange={(event) =>
                          isDocumentKind(event.target.value) && setKind(event.target.value)
                        }
                      >
                        {DOCUMENT_KINDS.map((item) => (
                          <option key={item.value} value={item.value}>
                            {item.label}
                          </option>
                        ))}
                      </select>
                      <Btn variant="quiet" disabled={!ready} onClick={() => setPreview(true)}>
                        Preview layout
                      </Btn>
                      {canCreate && (
                        <Btn
                          variant="quiet"
                          disabled={!ready}
                          onClick={() => void navigate(designerPath(kind, null))}
                        >
                          Customize a copy
                        </Btn>
                      )}
                    </>
                  }
                />
                <pre
                  ref={source}
                  role="region"
                  className={cn(
                    chromeText.xs,
                    focusRing,
                    'max-h-[70vh] overflow-auto p-[var(--erp-panel-pad,0.75rem)] font-mono text-ink',
                    wrap ? 'break-words whitespace-pre-wrap' : 'whitespace-pre',
                  )}
                  tabIndex={0}
                  aria-label="Standard layout markup"
                >
                  {lines.map((line, index) => (
                    <span
                      key={index}
                      data-line={index}
                      className={cn(active === index && 'bg-warnbg text-warn')}
                    >
                      {line}
                      {index < lines.length - 1 ? '\n' : ''}
                    </span>
                  ))}
                </pre>
              </>
            )}
          </ErpSection>
        )}
      </ErpStack>
      <PreviewSheet
        target={
          preview && ready ? { kind, title: `Standard ${kindLabel(kind)}`, templateId: null } : null
        }
        onClose={() => setPreview(false)}
        allowCopy={canCreate}
        showStandardLink={false}
      />
    </ErpPage>
  );
}
