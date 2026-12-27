import { useEffect, useState } from 'react';
import {
  Accordion,
  AccordionItem,
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  TextArea,
} from '@linearbits/sdk/ui';
import { CopyButton } from '@erp/components/CopyButton';
import { Alert } from '../components/Alert';
import type { RuleVocabulary } from '../lib/ruleFields';
import { gridToJdm, jdmToGrid } from './jdm';
import type { DecisionTableDoc } from './model';

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

/** The table in a document typed by hand. Throws what keeps it from being one. */
export function tableFromJson(text: string): DecisionTableDoc {
  let raw: unknown;
  try {
    raw = JSON.parse(text);
  } catch (err) {
    throw new Error(`This is not JSON: ${message(err)}`, { cause: err });
  }
  const read = jdmToGrid(raw);
  if (!read.doc) throw new Error(`The table cannot show this document: ${read.reason}.`);
  return read.doc;
}

function storedJson(doc: DecisionTableDoc, name: string): { text: string; problem: string } {
  try {
    return { text: JSON.stringify(gridToJdm(doc, name), null, 2), problem: '' };
  } catch (err) {
    return { text: '', problem: message(err) };
  }
}

/** The table as the document that is stored, to copy or to replace. */
function StoredDocument({
  name,
  doc,
  onChange,
  onPending,
}: {
  readonly name: string;
  readonly doc: DecisionTableDoc;
  readonly onChange: (doc: DecisionTableDoc) => void;
  readonly onPending: (pending: boolean) => void;
}) {
  const [typed, setTyped] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const stored = storedJson(doc, name);
  const settle = (text: string | null) => {
    setTyped(text);
    setError(null);
    onPending(text !== null);
  };
  useEffect(() => () => onPending(false), [onPending]);

  if (stored.problem && typed === null) {
    return <Alert tone="warn">Finish the table to see its document. {stored.problem}</Alert>;
  }
  const text = typed ?? stored.text;
  return (
    <div className="space-y-2">
      <Field
        label="Stored document"
        hint="The rule engine’s own format, JDM. What you change here is not in the table until you use it."
        error={error}
      >
        <TextArea
          rows={12}
          spellCheck={false}
          value={text}
          className="font-mono text-xs"
          onChange={(event) => {
            const next = event.target.value;
            settle(next === stored.text ? null : next);
          }}
        />
      </Field>
      <div className="flex flex-wrap items-center gap-2">
        {typed === null ? (
          <CopyButton value={text} label="Copy the document" text="Copy" />
        ) : (
          <>
            <Btn
              size="sm"
              variant="primary"
              onClick={() => {
                try {
                  onChange(tableFromJson(typed));
                  settle(null);
                } catch (err) {
                  setError(message(err));
                }
              }}
            >
              Use this document
            </Btn>
            <Btn size="sm" variant="quiet" onClick={() => settle(null)}>
              Discard what I typed
            </Btn>
          </>
        )}
      </div>
    </div>
  );
}

/** The names an expression calls the fields by, beside the labels the screen shows. */
function FieldNames({ words }: { readonly words: RuleVocabulary }) {
  return (
    <div
      tabIndex={0}
      role="region"
      aria-label="Names of the fields"
      className={cn(
        focusRing,
        'max-h-72 overflow-auto rounded-[var(--radius)] border border-edge bg-panel p-2',
      )}
    >
      {words.reads.map((group) => (
        <div key={`${group.name}|${group.label}`} className="mb-3 last:mb-0">
          <p className={cn(chromeText.xs, 'm-0 mb-1 font-semibold text-ink2')}>{group.label}</p>
          <dl className={cn(chromeText.xs, 'm-0 grid gap-x-3 gap-y-0.5 sm:grid-cols-2')}>
            {group.fields.map((field) => (
              <div key={field.path} className="flex min-w-0 items-baseline justify-between gap-2">
                <dt className="min-w-0 text-ink3 wrap-anywhere">{field.label}</dt>
                <dd className="m-0 min-w-0 font-mono text-ink wrap-anywhere">{field.path}</dd>
              </div>
            ))}
          </dl>
        </div>
      ))}
    </div>
  );
}

/** What only somebody who writes expressions needs: how values are read, the names, the document. */
export function ForDevelopers({
  name,
  doc,
  words,
  onChange,
  onPending,
}: {
  readonly name: string;
  readonly doc: DecisionTableDoc;
  readonly words: RuleVocabulary;
  readonly onChange: (doc: DecisionTableDoc) => void;
  /** Text typed into the document that is not in the table. */
  readonly onPending: (pending: boolean) => void;
}) {
  return (
    <Accordion>
      <AccordionItem title="For developers: expressions and the stored document">
        <div className="space-y-4">
          <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
            “Own expression” and “Own formula” take the expressions of the ZEN rule engine. A
            condition is a test of its column, as in{' '}
            <code className="font-mono text-xs">&gt; customer.credit_limit</code> or{' '}
            <code className="font-mono text-xs">startsWith($, &quot;B&quot;)</code>, where{' '}
            <code className="font-mono text-xs">$</code> is the field. A formula makes a value, as
            in <code className="font-mono text-xs">total * 0.1</code>. Text stands in double quotes
            there, and the engine tells the number 15 from the text “15”.
          </p>
          {words.reads.length > 0 && <FieldNames words={words} />}
          <StoredDocument name={name} doc={doc} onChange={onChange} onPending={onPending} />
        </div>
      </AccordionItem>
    </Accordion>
  );
}
