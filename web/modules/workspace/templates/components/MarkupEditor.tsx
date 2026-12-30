import { useState, type RefObject } from 'react';
import { AlertTriangleIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, INPUT_CLS, Skeleton, TextInput } from '@linearbits/sdk/ui';
import { formatCount, formatList } from '@erp/kit/format';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { BUILTIN_PARTIALS, type TemplateProblem } from '../lib/sampleData';

/** The layout's Handlebars source, with the references the sample data does not have. */
export function MarkupEditor({
  textRef,
  content,
  onChange,
  canEdit,
  problems,
  loading,
  failed,
}: {
  readonly textRef: RefObject<HTMLTextAreaElement | null>;
  readonly content: string;
  readonly onChange: (content: string) => void;
  readonly canEdit: boolean;
  readonly problems: readonly TemplateProblem[];
  /** A saved template's markup is still on its way. */
  readonly loading: boolean;
  /** The saved template's markup could not be read. */
  readonly failed: { readonly error: string; readonly onRetry: () => void } | null;
}) {
  const settled = !loading && !failed;
  const [query, setQuery] = useState('');
  const [replacement, setReplacement] = useState('');
  const matches = query ? content.split(query).length - 1 : 0;
  const find = () => {
    const el = textRef.current;
    if (!el || !matches) return;
    const next = content.indexOf(query, el.selectionEnd);
    const start = next < 0 ? content.indexOf(query) : next;
    el.focus();
    el.setSelectionRange(start, start + query.length);
  };
  return (
    <ErpSection
      title="Markup"
      actions={
        !settled ? null : problems.length > 0 ? (
          <Chip tone="warn">{`${formatCount(problems.length)} to check`}</Chip>
        ) : (
          <Chip tone="good">References all found</Chip>
        )
      }
    >
      <div className="flex flex-col gap-2 p-2">
        {settled && (
          <div className="flex flex-wrap items-center gap-2">
            <TextInput
              aria-label="Find in markup"
              placeholder="Find in markup"
              value={query}
              className="min-w-32 flex-1"
              onChange={(event) => setQuery(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === 'Enter') find();
              }}
            />
            <Btn size="xs" variant="quiet" disabled={!matches} onClick={find}>
              Find next
            </Btn>
            {canEdit && (
              <>
                <TextInput
                  aria-label="Replace with"
                  placeholder="Replace with"
                  value={replacement}
                  className="min-w-32 flex-1"
                  onChange={(event) => setReplacement(event.target.value)}
                />
                <Btn
                  size="xs"
                  variant="quiet"
                  disabled={!matches || query === replacement}
                  onClick={() => onChange(content.split(query).join(replacement))}
                >
                  Replace all
                </Btn>
              </>
            )}
            {query && (
              <span className={cn(chromeText.xs, 'text-ink3')} aria-live="polite">
                {formatCount(matches)} matches
              </span>
            )}
          </div>
        )}
        {failed ? (
          <LoadFailed
            title="Could not load this template."
            error={failed.error}
            onRetry={failed.onRetry}
            bare
          />
        ) : loading ? (
          <Skeleton className="h-[24rem] xl:h-[60vh]" ariaLabel="Loading the template" />
        ) : (
          <textarea
            ref={textRef}
            aria-label="Template markup"
            spellCheck={false}
            readOnly={!canEdit}
            value={content}
            onChange={(e) => onChange(e.target.value)}
            className={cn(
              INPUT_CLS,
              'min-h-[24rem] resize-y font-mono text-xs leading-relaxed xl:min-h-[60vh]',
            )}
          />
        )}
        {settled && problems.length > 0 && (
          <ul aria-label="References to check" className="flex flex-col gap-0.5">
            {problems.map((p) => (
              <li key={p.token} className={cn(chromeText.xs, 'flex items-start gap-1.5 text-warn')}>
                <AlertTriangleIcon aria-hidden="true" className="mt-0.5 size-3 shrink-0" />
                <span>
                  <code className="font-mono">{p.token}</code> {p.message}
                </span>
              </li>
            ))}
          </ul>
        )}
        <p className={cn(chromeText.xs, 'text-ink3')}>
          Handlebars. Built-in partials: {formatList(BUILTIN_PARTIALS)}.
        </p>
      </div>
    </ErpSection>
  );
}
