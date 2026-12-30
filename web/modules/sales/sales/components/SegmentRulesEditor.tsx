import { useState } from 'react';
import { ListChecksIcon, PlusIcon } from 'lucide-react';
import { Btn, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { fetchEntitiesById, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { useCustomFields } from '@erp/hooks/useRoleView';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpSection } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { num, text } from '../lib/documents';
import { errorText } from '../lib/format';
import {
  describeRule,
  draftsOf,
  fetchSegmentChoices,
  newRule,
  previewRules,
  rulesFrom,
  sameRules,
  saveSegmentRules,
  storedRules,
  type RuleDraft,
  type SegmentFigures,
  type SegmentMatch,
} from '../lib/segmentRules';
import { SegmentRuleRow, type SegmentChoices } from './SegmentRuleRow';

const MATCH = [
  { value: 'all', label: 'All of these' },
  { value: 'any', label: 'Any of these' },
] as const;

/** The customer groups to choose from, with the ones a rule already names. */
async function loadGroupChoices(named: readonly string[], signal: AbortSignal) {
  const { items } = await listEntities('CustomerGroup', {
    sort: 'name',
    size: 100,
    fields: ['id', 'name'],
    signal,
  });
  const missing = named.filter((id) => !items.some((g) => g.id === id));
  const more = missing.length
    ? await fetchEntitiesById('CustomerGroup', missing, signal, ['name']).catch(() => [])
    : [];
  return [...items, ...more].map((g) => ({ value: text(g.id), label: text(g['name']) || 'Group' }));
}

const asChoices = (list: readonly string[] | undefined) =>
  (list ?? []).map((v) => ({ value: v, label: v }));

/** Who belongs in the segment: read by everybody who sees it, changed by who may. */
export function SegmentRulesEditor({
  segment,
  mayEdit,
}: {
  readonly segment: ErpRecord;
  readonly mayEdit: boolean;
}) {
  const toast = useToast();
  const currency = useErpCurrency();
  const own = useCustomFields('Customer');
  const id = text(segment.id);
  const stored = storedRules(segment);
  const storedMatch: SegmentMatch = segment['rules_match'] === 'any' ? 'any' : 'all';
  const [rules, setRules] = useState<readonly RuleDraft[]>(() => draftsOf(stored));
  const [match, setMatch] = useState<SegmentMatch>(storedMatch);
  const [busy, setBusy] = useState<'save' | 'count' | null>(null);
  const [error, setError] = useState<{ readonly key: string; readonly text: string } | null>(null);
  const [preview, setPreview] = useState<SegmentFigures | null>(null);
  const [removed, setRemoved] = useState<{ rule: RuleDraft; index: number } | null>(null);
  const delta = preview ? preview.customers - num(segment['customer_count']) : 0;
  const dirty = match !== storedMatch || !sameRules(rules, stored);
  const { prompt } = useUnsavedChanges(dirty && busy !== 'save');

  const named = stored.flatMap((r) =>
    r.field === 'group' && Array.isArray(r.value) ? r.value.map(String) : [],
  );
  const groups = useErpResource(
    mayEdit || named.length ? `entity:CustomerGroup:segment-choices:${named.join(',')}` : null,
    (signal) => loadGroupChoices(named, signal),
  );
  const seen = useErpResource(mayEdit ? 'customers:segment-choices' : null, fetchSegmentChoices);
  const choices: SegmentChoices = {
    groups: groups.data ?? [],
    cities: asChoices(seen.data?.cities),
    tags: asChoices(seen.data?.tags),
  };

  const change = (next: readonly RuleDraft[]) => {
    setRules(next);
    setPreview(null);
    setError(null);
  };
  const run = async (what: 'save' | 'count') => {
    const asked = rulesFrom(rules);
    if (!asked.ok) {
      setError({ key: asked.key, text: asked.error });
      return;
    }
    setBusy(what);
    setError(null);
    try {
      if (what === 'count') {
        setPreview(await previewRules(match, asked.rules, new AbortController().signal));
      } else {
        const figures = await saveSegmentRules(id, match, asked.rules);
        setPreview(null);
        setRemoved(null);
        toast.push(
          asked.rules.length
            ? `Saved. ${countOf(figures.customers, 'customer')} in the segment`
            : 'Saved. The segment is empty',
          'success',
        );
      }
    } catch (err) {
      const at = /^rules\.(\d+)$/.exec(fieldOf(err))?.[1];
      setError({
        key: rules[Number(at ?? -1)]?.key ?? '',
        text: errorText(err, 'It was not saved.'),
      });
    } finally {
      setBusy(null);
    }
  };

  if (!mayEdit) {
    const words = {
      own,
      money: (v: number) => formatMoney(v, currency),
      groupName: (g: string) => choices.groups.find((c) => c.value === g)?.label,
    };
    return (
      <ErpSection title="Who belongs in it" icon={ListChecksIcon} padded>
        {stored.length === 0 ? (
          <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
            No rules are set, so nobody is in it.
          </p>
        ) : (
          <>
            <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
              {storedMatch === 'any' ? 'Any of these holds:' : 'All of these hold:'}
            </p>
            <ul className={cn(chromeText.sm, 'm-0 flex flex-col gap-1 ps-5 text-ink')}>
              {stored.map((r, index) => (
                <li key={index}>{describeRule(r, words)}</li>
              ))}
            </ul>
          </>
        )}
      </ErpSection>
    );
  }
  return (
    <ErpSection
      title="Who belongs in it"
      icon={ListChecksIcon}
      description="Active customers who keep to these rules. It is worked out again every day."
      padded
    >
      <form
        noValidate
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (!busy) void run('save');
        }}
      >
        {error && !error.key && <ErpFormError>{error.text}</ErpFormError>}
        {rules.length > 1 && (
          <fieldset className="m-0 min-w-0 border-0 p-0" disabled={busy !== null}>
            <Segments
              label="How many of the rules must hold"
              value={match}
              options={MATCH}
              onChange={(next: SegmentMatch) => {
                if (busy) return;
                setMatch(next);
                setPreview(null);
                setError(null);
              }}
            />
          </fieldset>
        )}
        {rules.length > 0 && (
          <ol aria-label="Rules" className="m-0 flex list-none flex-col gap-2 p-0">
            {rules.map((rule, i) => (
              <SegmentRuleRow
                key={rule.key}
                n={i + 1}
                rule={rule}
                own={own}
                choices={choices}
                currency={currency ?? ''}
                disabled={busy !== null}
                error={error?.key === rule.key ? error.text : null}
                onChange={(next) => change(rules.map((r) => (r.key === rule.key ? next : r)))}
                onRemove={() => {
                  setRemoved({ rule, index: i });
                  change(rules.filter((r) => r.key !== rule.key));
                }}
                onDuplicate={
                  rules.length < 20
                    ? () =>
                        change([
                          ...rules.slice(0, i + 1),
                          { ...rule, key: crypto.randomUUID() },
                          ...rules.slice(i + 1),
                        ])
                    : undefined
                }
              />
            ))}
          </ol>
        )}
        <div className="flex flex-wrap items-center gap-2">
          <Btn
            type="button"
            disabled={busy !== null || rules.length >= 20}
            icon={<PlusIcon className="size-3.5" />}
            onClick={() => change([...rules, newRule()])}
          >
            Add a rule
          </Btn>
          {removed && (
            <Btn
              type="button"
              variant="quiet"
              disabled={busy !== null || rules.length >= 20}
              onClick={() => {
                change([
                  ...rules.slice(0, removed.index),
                  removed.rule,
                  ...rules.slice(removed.index),
                ]);
                setRemoved(null);
              }}
            >
              Undo remove
            </Btn>
          )}
          {rules.length > 0 && (
            <Btn
              type="button"
              variant="quiet"
              loading={busy === 'count'}
              disabled={busy !== null}
              onClick={() => void run('count')}
            >
              Count them
            </Btn>
          )}
          <span role="status" className={cn(chromeText.sm, 'text-ink2')}>
            {preview &&
              `${countOf(preview.customers, 'customer')}, who spent ${formatMoney(preview.avg_spent, currency)} on average`}
            {preview && segment['customer_count'] != null && (
              <span className="block">
                {delta
                  ? `${formatCount(Math.abs(delta))} ${delta > 0 ? 'more' : 'fewer'} than the saved segment`
                  : 'Same count as the saved segment'}
              </span>
            )}
          </span>
          {dirty && (
            <span className="ms-auto flex gap-2">
              <Btn
                type="button"
                variant="quiet"
                disabled={busy !== null}
                onClick={() => {
                  change(draftsOf(stored));
                  setMatch(storedMatch);
                  setRemoved(null);
                }}
              >
                Discard
              </Btn>
              <Btn
                type="submit"
                variant="primary"
                loading={busy === 'save'}
                disabled={busy !== null}
              >
                Save rules
              </Btn>
            </span>
          )}
        </div>
      </form>
      {prompt}
    </ErpSection>
  );
}

/** The field a refused save names, `rules.2` for the third rule. */
function fieldOf(err: unknown): string {
  const details = (err as { details?: { field?: unknown } } | null)?.details;
  return typeof details?.field === 'string' ? details.field : '';
}
