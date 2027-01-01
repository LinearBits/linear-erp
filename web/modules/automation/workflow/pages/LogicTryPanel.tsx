import { useMemo, useState, type FormEvent } from 'react';
import { FlaskConicalIcon, PlayIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Field } from '@linearbits/sdk/ui';
import { entityNoun } from '@erp/kit/entity';
import { withArticle } from '@erp/components/automationWords';
import { ErpColumns, ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { Segments } from '@erp/components/Segments';
import { formatList } from '@erp/kit/format';
import { Alert } from '../components/Alert';
import type { DecidingRow } from '../decision-table/decidingRows';
import { namesRead } from '../decision-table/namesRead';
import type { RuleOption, RuleVocabulary } from '../lib/ruleFields';
import { LogicTryFields } from './LogicTryFields';
import { LogicTryForDevelopers } from './LogicTryForDevelopers';
import { LogicTryOutcome } from './LogicTryOutcome';
import { isCurrent, type RuleTrying, type TriedRule } from './useRuleTry';

/** Moments a rule is asked at before a record is there. */
const WITHOUT_RECORD: ReadonlySet<string> = new Set(['', 'create', 'action']);

/** The fields on the form: what the rule reads, what it is usually told, and what somebody added. */
const onForm = (trying: RuleTrying, read: Iterable<string>, status: string): ReadonlySet<string> =>
  new Set([
    ...read,
    ...trying.usual,
    ...trying.added,
    ...(trying.moment === 'status' && status ? [status] : []),
  ]);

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
  ruleWords,
  roles,
  sample,
  severalSteps,
  published,
  mayEdit,
  busy,
  onShow,
  onViewFlow,
  onSave,
  onExecute,
}: {
  readonly ruleKey: string;
  readonly trying: RuleTrying;
  /** Null while there is no rule to try. */
  readonly rule: TriedRule | null;
  readonly words: RuleVocabulary;
  readonly ruleWords: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  readonly sample: Readonly<Record<string, unknown>> | undefined;
  /** The rule has steps around its table, which can be tried together. */
  readonly severalSteps: boolean;
  readonly published: boolean;
  /** Whoever may only look tries the rule as it is saved, and not with JSON. */
  readonly mayEdit: boolean;
  readonly busy: boolean;
  readonly onShow: (row?: DecidingRow) => void;
  /** Optional in-place flow jump when rendered inside LogicFlowDialog. */
  readonly onViewFlow?: (() => void) | undefined;
  readonly onSave: () => void;
  readonly onExecute: (told: Readonly<Record<string, unknown>>) => Promise<boolean>;
}) {
  const { moment, last, error, whole } = trying;
  const [sent, setSent] = useState(false);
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
  const noRecord = needsRecord && trying.recordId === '';
  const missing = trying.fields.filter((field) => trying.missing.includes(field.path));
  const submit = (event: FormEvent) => {
    event.preventDefault();
    const incomplete = noRecord || missing.length > 0;
    setSent(incomplete);
    if (!incomplete) void trying.run(rule);
  };
  const stale = last !== null && !isCurrent(last, rule);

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
                    sent && noRecord ? `Choose ${withArticle(noun)} to try the rule on.` : null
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
                shown={onForm(trying, read, words.statusField)}
                values={trying.values}
                roles={roles}
                add={moment ? 'Change another field' : 'Tell it something else'}
                blankHint={blankHint(moment, noun)}
                onType={trying.type}
                onAdd={trying.add}
              />
              {sent && missing.length > 0 && (
                <Alert tone="bad">
                  Fill in {formatList(missing.map((field) => field.label))}. The rule cannot be
                  asked without {missing.length === 1 ? 'it' : 'them'}.
                </Alert>
              )}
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
            <LogicTryOutcome
              ruleKey={ruleKey}
              last={last}
              words={words}
              ruleWords={ruleWords}
              stale={stale}
              onShow={onShow}
              onViewFlow={onViewFlow}
            />
          ) : (
            <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
              Try it, and you read here what the rule decides and which row decided it.
            </p>
          )}
        </ErpSection>
      </ErpColumns>
      {!moment && mayEdit && (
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
