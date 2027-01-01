import { useId, useMemo, useState, type FormEvent } from 'react';
import { ArrowRightIcon, SparklesIcon } from 'lucide-react';
import { Btn, Field, Notice, TextInput } from '@linearbits/sdk/ui';
import { fetchRulePlaces } from '@erp/components/automationIndex';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { useModuleTitle } from '@erp/components/registryContext';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ChoiceCards, type ChoiceCard } from '../components/ChoiceCards';
import { ChoicePicker } from '../components/ChoicePicker';
import { ReadGate } from '../components/ReadGate';
import type { LogicRule } from '../lib/logicCatalog';
import { ruleSubjects, subjectOf, type NewRule, type RuleShape } from '../lib/newRule';
import { RULE_PLACES_KEY } from '../lib/ruleGuide';

const SHAPES: readonly ChoiceCard[] = [
  {
    value: 'table',
    label: 'A table',
    description: 'Each row says when it applies and what then happens. Right for most rules.',
  },
  {
    value: 'tree',
    label: 'A decision tree',
    description: 'Splits the way first, and can ask several tables one after another.',
  },
];

/**
 * Adds a rule of the company's own in a two-column cockpit: choose what and
 * when on the left, name and structure on the right.
 */
export function LogicAddRuleSheet({
  place,
  startShape,
  rules,
  onAdd,
  onOpenRule,
  onClose,
}: {
  /** The place a link chose: the key of the rule that would stand there, or its start; else empty. */
  readonly place: string;
  readonly startShape: RuleShape;
  /** The rules there are, to find one that stands at the place already. */
  readonly rules: readonly LogicRule[];
  readonly onAdd: (ruleKey: string, rule: NewRule) => void;
  readonly onOpenRule: (ruleKey: string) => void;
  readonly onClose: () => void;
}) {
  const formId = useId();
  const moduleTitle = useModuleTitle();
  const places = useErpResource(RULE_PLACES_KEY, fetchRulePlaces);
  const subjects = useMemo(() => (places.data ? ruleSubjects(places.data) : []), [places.data]);
  const choices = useMemo(
    () =>
      subjects
        .map(({ id, title, module }) => ({ value: id, label: title, group: moduleTitle(module) }))
        .sort((a, b) => a.group.localeCompare(b.group) || a.label.localeCompare(b.label)),
    [subjects, moduleTitle],
  );
  const [picked, setPicked] = useState('');
  const [moment, setMoment] = useState(place);
  const [name, setName] = useState('');
  const [shape, setShape] = useState<RuleShape>(startShape);
  const [tried, setTried] = useState(false);

  const linked = place ? subjectOf(subjects, place) : undefined;
  const subject = picked ? subjects.find(({ id }) => id === picked) : linked;
  const moments = subject?.moments ?? [];
  const key = (moments.find((each) => each.key === moment) ?? moments[0])?.key ?? '';
  const ruleAt = (at: string) => rules.find((rule) => rule.key === at);
  const taken = ruleAt(key);

  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (taken) onOpenRule(key);
    else if (key && name.trim()) onAdd(key, { name: name.trim(), shape });
    else setTried(true);
  };

  return (
    <ErpDialog
      open
      size="xlarge"
      padded={false}
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-100 text-ink2">
          <SparklesIcon className="size-4" aria-hidden="true" />
        </span>
      }
      onClose={onClose}
      dirty={picked !== '' || name.trim() !== ''}
      title="Add a rule"
      subtitle="It refuses something, asks for a role, or fills in a field, at the moment you choose."
      className="md:max-w-[min(66rem,calc(100vw-2rem))]"
      footer={
        <>
          <ErpDialogCancel />
          <Btn
            type="submit"
            form={formId}
            variant="primary"
            disabled={!places.data}
            icon={<ArrowRightIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />}
          >
            {taken ? 'Open that rule' : 'Write the rule'}
          </Btn>
        </>
      }
    >
      <form id={formId} onSubmit={submit} noValidate className="flex min-h-0 flex-1 flex-col">
        <ReadGate
          read={places}
          ready={places.data !== undefined}
          what="the places a rule can stand"
        >
          <div className="grid min-h-0 flex-1 grid-cols-1 divide-y divide-border-default md:grid-cols-2 md:divide-x md:divide-y-0">
            <div className="flex min-w-0 flex-col gap-4 p-4 sm:p-5 md:overflow-y-auto">
              {place && !linked && !picked && (
                <Notice
                  compact
                  badge="Choose again"
                  badgeTone="warning"
                  title="No rule can stand at the place this link names"
                  description="Its app may be turned off. Choose another place below."
                />
              )}
              <Field
                label="What is it about?"
                required
                hint="A record, such as a sales order, or something somebody does, such as opening a till."
                error={tried && !subject ? 'Choose what the rule is about.' : undefined}
              >
                <ChoicePicker
                  label="What is it about?"
                  placeholder="Search: sales order, customer, till…"
                  empty="Nothing by that name. Only apps that are turned on are listed."
                  value={subject?.id ?? ''}
                  choices={choices}
                  onChange={setPicked}
                />
              </Field>
              {subject && (
                <ChoiceCards
                  label="When is it asked?"
                  value={key}
                  choices={moments.map(({ key: at, when }) => {
                    const rule = ruleAt(at);
                    return {
                      value: at,
                      label: when,
                      description: rule && `There is a rule here: ${rule.title}`,
                    };
                  })}
                  onChange={setMoment}
                />
              )}
            </div>
            <div className="flex min-w-0 flex-col gap-4 bg-surface-75/40 p-4 sm:p-5 md:overflow-y-auto">
              {taken ? (
                <Notice
                  compact
                  badge="One for each moment"
                  badgeTone="default"
                  title={`“${taken.title}” is asked at this moment`}
                  description="Add what you need to it. One rule can hold many rows."
                />
              ) : (
                <>
                  <Field
                    label="What do you call it?"
                    required
                    hint="People read the name when the rule stops them."
                    error={tried && !name.trim() ? 'Give the rule a name.' : undefined}
                  >
                    <TextInput
                      value={name}
                      placeholder="Large orders need a manager"
                      onChange={({ target }) => setName(target.value)}
                    />
                  </Field>
                  <ChoiceCards
                    label="How do you want to write it?"
                    value={shape}
                    choices={SHAPES}
                    onChange={(next) => setShape(next === 'tree' ? 'tree' : 'table')}
                  />
                </>
              )}
            </div>
          </div>
        </ReadGate>
      </form>
    </ErpDialog>
  );
}
