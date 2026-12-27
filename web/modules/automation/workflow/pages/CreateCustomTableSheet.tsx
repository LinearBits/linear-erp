import { useState, type FormEvent } from 'react';
import { PlusIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import type { DecisionTableDoc } from '../decision-table/model';
import { rowsInWords } from '../decision-table/tableInWords';
import { useTableStarters } from '../decision-table/useTableStarters';
import { CUSTOM_RULE_PREFIX } from '../lib/logicCatalog';

const CUSTOM_SLUG_RE = /^[a-z0-9](?:[a-z0-9._-]{0,61}[a-z0-9])?$/;

export function slugifyCustomTableName(name: string): string {
  return name
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9._-]+/g, '_')
    .replace(/\.{2,}/g, '.')
    .replace(/^[^a-z0-9]+|[^a-z0-9]+$/g, '')
    .slice(0, 62);
}

export function isValidCustomSlug(slug: string): boolean {
  return slug !== '' && !slug.includes('..') && CUSTOM_SLUG_RE.test(slug);
}

const BLANK_CUSTOM_DOC: DecisionTableDoc = {
  hitPolicy: 'first',
  inputs: ['category'],
  outputs: ['result'],
  rules: [
    {
      id: 'rule_1',
      when: { category: { op: 'any', value: '' } },
      then: { result: '"default"' },
      description: 'Default fallback row',
    },
  ],
};

/** Sheet to create a governed standalone custom decision table (`custom.<slug>`). */
export function CreateCustomTableSheet({
  open,
  busy,
  existingKeys,
  onCreate,
  onClose,
}: {
  readonly open: boolean;
  readonly busy: boolean;
  readonly existingKeys: ReadonlySet<string>;
  readonly onCreate: (logicKey: string, name: string, doc: DecisionTableDoc) => Promise<boolean>;
  readonly onClose: () => void;
}) {
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [slugTouched, setSlugTouched] = useState(false);
  const [starterId, setStarterId] = useState('blank');

  const { view } = useTableStarters();
  const starter = view.templates.find((item) => item.id === starterId);
  const starterDoc = starter?.payload.doc ?? BLANK_CUSTOM_DOC;

  const trimmedName = name.trim();
  const normalizedSlug = slug.trim().toLowerCase();
  const logicKey = `${CUSTOM_RULE_PREFIX}${normalizedSlug}`;
  const duplicate = normalizedSlug !== '' && existingKeys.has(logicKey);
  const slugError =
    normalizedSlug === ''
      ? undefined
      : !isValidCustomSlug(normalizedSlug)
        ? 'Use lowercase letters, numbers, underscores, hyphens, or single dots.'
        : duplicate
          ? `A custom table with key "${logicKey}" already exists.`
          : undefined;
  const canSubmit = trimmedName !== '' && isValidCustomSlug(normalizedSlug) && !duplicate && !busy;

  const resetAndClose = () => {
    setName('');
    setSlug('');
    setSlugTouched(false);
    setStarterId('blank');
    onClose();
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!canSubmit) return;
    const created = await onCreate(logicKey, trimmedName, starterDoc);
    if (!created) return;
    if (starter) view.library.markUsed(starter.id);
    setName('');
    setSlug('');
    setSlugTouched(false);
    setStarterId('blank');
  };

  return (
    <Sheet
      open={open}
      onClose={resetAndClose}
      dirty={name !== '' || slug !== '' || starterId !== 'blank'}
      busy={busy}
      title="New custom decision table"
      subtitle="Create a company-owned decision table for automation workflows. It starts as a draft and follows the full validate and publish lifecycle."
    >
      <form onSubmit={(e) => void handleSubmit(e)}>
        <ErpStack>
          <Field label="Table name" required>
            <TextInput
              value={name}
              placeholder="Shipping tier routing"
              onChange={(e) => {
                const next = e.target.value;
                setName(next);
                if (!slugTouched) setSlug(slugifyCustomTableName(next));
              }}
            />
          </Field>
          <Field
            label="Table key"
            required
            hint={`Stored as ${normalizedSlug ? logicKey : 'custom.<slug>'} so workflows can reference it.`}
            error={slugError}
          >
            <div className="flex items-center gap-1.5">
              <span className="font-mono text-xs text-ink3">{CUSTOM_RULE_PREFIX}</span>
              <TextInput
                className="flex-1 font-mono"
                value={slug}
                placeholder="shipping_tier"
                onChange={(e) => {
                  setSlugTouched(true);
                  setSlug(e.target.value.toLowerCase());
                }}
              />
            </div>
          </Field>
          <Field label="Start from" hint={starter?.description}>
            <select
              className={cn(INPUT_CLS, 'erp-select')}
              value={starterId}
              onChange={(e) => setStarterId(e.target.value)}
            >
              <option value="blank">Blank table (1 input, 1 output, catch-all row)</option>
              {view.templates.map((item) => (
                <option key={item.id} value={item.id}>
                  {item.title}
                </option>
              ))}
            </select>
          </Field>
          {starter && (
            <section className="flex flex-col gap-1.5">
              <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>What it decides</h3>
              <ol
                className={cn(chromeText.xs, 'm-0 flex list-decimal flex-col gap-1 ps-5 text-ink2')}
              >
                {rowsInWords(starterDoc).map((row) => (
                  <li key={row}>{row}</li>
                ))}
              </ol>
            </section>
          )}
          <div className="flex justify-end gap-2 pt-2">
            <SheetCancel />
            <Btn
              type="submit"
              variant="primary"
              disabled={!canSubmit}
              loading={busy}
              icon={<PlusIcon aria-hidden="true" className="size-3.5" />}
            >
              Create custom table
            </Btn>
          </div>
        </ErpStack>
      </form>
    </Sheet>
  );
}
