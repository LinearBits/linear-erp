import { useMemo, useState, type FormEvent } from 'react';
import { FlaskConicalIcon, PlayIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Field } from '@linearbits/sdk/ui';
import { entityNoun } from '@erp/kit/entity';
import { withArticle } from '@erp/components/automationWords';
import { ErpColumns, ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { Segments } from '@erp/components/Segments';
import { Alert } from '../components/Alert';
import { namesRead } from '../decision-table/namesRead';
import type { RuleOption, RuleVocabulary } from '../lib/ruleFields';
import { LogicTryFields } from './LogicTryFields';
import { LogicTryForDevelopers } from './LogicTryForDevelopers';
import { LogicTryOutcome } from './LogicTryOutcome';
import type { RuleTrying, TriedRule } from './useRuleTry';

/** What a record's status is kept in; one that is only switched on or off has no more. */
const STATUS_FIELDS = ['status', 'is_active'];
/** Moments a rule is asked at before a record is there. */
const WITHOUT_RECORD: ReadonlySet<string> = new Set(['', 'create', 'action']);

/** The fields on the form: what the rule reads, what it is usually told, and what somebody added. */
function onForm(trying: RuleTrying, read: Iterable<string>): ReadonlySet<string> {
  const usual = trying.moment === '' ? Object.keys(trying.values) : [];
  const status =
    trying.moment === 'status'
      ? STATUS_FIELDS.find((name) => trying.fields.some((field) => field.path === name))
      : undefined;
  return new Set([...read, ...usual, ...trying.added, ...(status ? [status] : [])]);
}

function blankHint(moment: string, noun: string): string | undefined {
  if (moment === 'create') {
    return `A field you leave empty is taken from the ${noun} you chose, or not told to the rule.`;
  }
  return moment === 'update' || moment === 'status'
    ? `Leave a field empty to keep what the ${noun} has.`
    : undefined;
}

/**
 * Tries a rule before it decides anything: on a record chosen by its name, or
 * with what the ERP would tell it. Nothing is changed or sent.
 */
export function LogicTryPanel({
  ruleKey,
  trying,
  rule,
  words,
  roles,
  sample,
  severalSteps,
  published,
  busy,
  onShow,
  onSave,
  onExecute,
}: {
  readonly ruleKey: string;
  readonly trying: RuleTrying;
  /** Null while there is no rule to try. */
  readonly rule: TriedRule | null;
  readonly words: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  readonly sample: Readonly<Record<string, unknown>> | undefined;
  /** The rule has steps around its table, which can be tried together. */
  readonly severalSteps: boolean;
  readonly published: boolean;
  readonly busy: boolean;
  readonly onShow: () => void;
  readonly onSave: () => void;
  readonly onExecute: (told: Readonly<Record<string, unknown>>) => Promise<boolean>;
}) {
  const { moment, last, error, whole } = trying;
  const [missing, setMissing] = useState(false);
  const read = useMemo(() => (rule ? namesRead(rule, words) : []), [rule, words]);
  if (!rule) {
    return (
      <EmptyState
        className="py-10"
        icon={<FlaskConicalIcon />}
        title="There is nothing to try yet"
        hint="Write the rule first. You can try it before you save or publish it."
      />
    );
  }
  const about = moment ? words.about : '';
  const noun = about ? entityNoun(about) : 'record';
  const needsRecord = !WITHOUT_RECORD.has(moment);
  if (needsRecord && !about) {
    return (
      <EmptyState
        className="py-10"
        icon={<FlaskConicalIcon />}
        title="You cannot try this rule"
        hint="It is about records your role may not open. Ask somebody who may open them to try it."
      />
    );
  }
  const submit = (event: FormEvent) => {
    event.preventDefault();
    const incomplete = needsRecord && trying.recordId === '';
    setMissing(incomplete);
    if (!incomplete) void trying.run(rule);
  };
  const stale = last !== null && (last.doc !== rule.doc || last.graph !== rule.graph);

  return (
    <ErpStack>
      <ErpColumns cols={2}>
        <ErpSection
          id="rule-try"
          title={about ? `Try it on ${withArticle(noun)}` : 'Try it'}
          description={
            moment
              ? 'The rule is asked as if you made the change now. Nothing is changed or sent.'
              : 'The rule is asked with what you fill in. Nothing is changed or sent.'
          }
          collapsible={false}
          landmark
          padded
        >
          <form onSubmit={submit}>
            <ErpStack tight>
              {about && (
                <Field
                  label={needsRecord ? `Which ${noun}?` : `Start from ${withArticle(noun)}`}
                  required={needsRecord}
                  error={
                    missing && trying.recordId === ''
                      ? `Choose ${withArticle(noun)} to try the rule on.`
                      : null
                  }
                >
                  <RefPicker
                    entity={about}
                    name="record"
                    label={needsRecord ? `Which ${noun}?` : `Start from ${withArticle(noun)}`}
                    allowCreate={false}
                    value={trying.recordId}
                    onChange={trying.setRecordId}
                  />
                </Field>
              )}
              {severalSteps && (
                <div className="space-y-1">
                  <Segments
                    label="What to try"
                    value={whole ? 'whole' : 'table'}
                    onChange={(next) => trying.setWhole(next === 'whole')}
                    options={[
                      { value: 'table', label: 'Only this table' },
                      { value: 'whole', label: 'The whole rule' },
                    ]}
                  />
                  {whole && !rule.saved && (
                    <p
                      className={cn(
                        chromeText.xs,
                        'm-0 flex flex-wrap items-center gap-2 text-ink2',
                      )}
                    >
                      The whole rule is tried as it is saved, without your latest changes.
                      <Btn size="xs" variant="ghost" disabled={busy} onClick={onSave}>
                        Save them
                      </Btn>
                    </p>
                  )}
                </div>
              )}
              <LogicTryFields
                fields={trying.fields}
                shown={onForm(trying, read)}
                values={trying.values}
                roles={roles}
                add={moment ? 'Change another field' : 'Tell it something else'}
                blankHint={blankHint(moment, noun)}
                onType={trying.type}
                onAdd={trying.add}
              />
              <div>
                <Btn
                  type="submit"
                  variant="primary"
                  loading={trying.busy}
                  icon={<PlayIcon aria-hidden="true" className="size-3.5" />}
                >
                  Try it
                </Btn>
              </div>
            </ErpStack>
          </form>
        </ErpSection>
        <ErpSection id="rule-try-outcome" title="What it says" collapsible={false} landmark padded>
          {error ? (
            <Alert tone="bad">{error}</Alert>
          ) : last ? (
            <LogicTryOutcome last={last} words={words} stale={stale} onShow={onShow} />
          ) : (
            <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
              Try it, and you read here what the rule decides and which row decided it.
            </p>
          )}
        </ErpSection>
      </ErpColumns>
      {!moment && (
        <LogicTryForDevelopers
          ruleKey={ruleKey}
          trying={trying}
          sample={sample}
          published={published}
          busy={busy || trying.busy}
          onExecute={onExecute}
        />
      )}
    </ErpStack>
  );
}
