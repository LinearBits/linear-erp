import type { ReactNode } from 'react';
import { PlusIcon, XIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  Hint,
  RADIUS_CTRL,
  TextArea,
  TextInput,
} from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { useAutomationCatalog } from '../lib/automationCatalog';
import { nextCaseId } from '../lib/graph';
import {
  branchCaseLabel,
  CUSTOM_CRON_EVENT,
  DEFAULT_BRANCH_SELECTOR,
  delayMilliseconds,
  isScheduleEvent,
  MAX_RETRIES,
  RECORD_TYPE_EVENTS,
  STATUS_CHANGE_EVENT,
  TRIGGER_EVENTS,
} from '../lib/stepKinds';
import { DELAY_UNITS, type WorkflowNode, type WorkflowNodeData } from '../lib/types';
import { DELAY_UNIT_LABELS } from '../components/visuals';
import { ActionFields } from './ActionFields';
import { EntityTypePicker } from './EntityTypePicker';
import { MONO_CLS, SELECT_CLS, type Patch } from './fieldKit';

const OTHER_EVENT = '__other';
const TRIGGER_GROUPS = [...new Set(TRIGGER_EVENTS.map((e) => e.group))];

/** A titled group of settings in the inspector, under a hairline. */
export function InspectorSection({
  title,
  children,
}: {
  readonly title: string;
  readonly children: ReactNode;
}) {
  return (
    <section className="flex flex-col gap-3 border-t border-edge pt-3">
      <h3 className={cn(chromeText.xs, 'font-medium tracking-wide text-ink3 uppercase')}>
        {title}
      </h3>
      {children}
    </section>
  );
}

function TriggerFields({
  data,
  onChange,
}: {
  readonly data: WorkflowNodeData;
  readonly onChange: Patch;
}) {
  const catalog = useAutomationCatalog();
  const event = data.event ?? '';
  const staticKnown = TRIGGER_EVENTS.some((e) => e.value === event);
  const liveErpTriggers = (catalog.data?.triggers ?? []).filter(
    (t) =>
      t.category === 'erp' && t.eventName && !TRIGGER_EVENTS.some((e) => e.value === t.eventName),
  );
  const liveKnown = liveErpTriggers.some((t) => t.eventName === event);
  const known = staticKnown || liveKnown;
  const selectedLive = liveErpTriggers.find((t) => t.eventName === event);
  return (
    <>
      <Field
        label="Starts when"
        error={
          selectedLive && !selectedLive.moduleEnabled
            ? `Module "${selectedLive.module}" is disabled for this workspace.`
            : undefined
        }
      >
        <select
          className={SELECT_CLS}
          value={known ? event : OTHER_EVENT}
          onChange={(e) =>
            onChange({ event: e.target.value === OTHER_EVENT ? '' : e.target.value })
          }
        >
          {TRIGGER_GROUPS.map((group) => (
            <optgroup key={group} label={group}>
              {TRIGGER_EVENTS.filter((e) => e.group === group).map((e) => (
                <option key={e.value} value={e.value}>
                  {e.label}
                </option>
              ))}
            </optgroup>
          ))}
          {liveErpTriggers.length > 0 && (
            <optgroup label="All ERP module events">
              {liveErpTriggers.map((t) => (
                <option key={t.eventName} value={t.eventName}>
                  {t.label} ({t.eventName}){t.moduleEnabled ? '' : ' — module off'}
                </option>
              ))}
            </optgroup>
          )}
          <option value={OTHER_EVENT}>Another ERP event…</option>
        </select>
      </Field>
      {!known && (
        <Field
          label="ERP event"
          hint="The event name the ERP publishes, such as quotation.accepted."
        >
          <TextInput
            className={MONO_CLS}
            value={event}
            placeholder="quotation.accepted"
            onChange={(e) => onChange({ event: e.target.value })}
          />
        </Field>
      )}
      {event === CUSTOM_CRON_EVENT && (
        <Field label="Cron schedule" hint="Minute, hour, day of month, month, day of week.">
          <TextInput
            className={MONO_CLS}
            value={data.cron ?? ''}
            placeholder="30 8 * * 1-5"
            onChange={(e) => onChange({ cron: e.target.value })}
          />
        </Field>
      )}
      {isScheduleEvent(event) && (
        <Field label="Time zone" hint="The company's time zone when empty.">
          <TextInput
            value={data.cronTimezone ?? ''}
            placeholder="Asia/Riyadh"
            onChange={(e) => onChange({ cronTimezone: e.target.value })}
          />
        </Field>
      )}
      {RECORD_TYPE_EVENTS.has(event) && (
        <EntityTypePicker
          label="Record type"
          value={data.entityType ?? ''}
          capability="any"
          allowEmpty
          emptyLabel="Any record"
          hint="Any record when empty."
          onValue={(entityType) => onChange({ entityType })}
        />
      )}
      {event === STATUS_CHANGE_EVENT && (
        <Field label="Moved to status" hint="Any status when empty.">
          <TextInput
            value={data.toStatus ?? ''}
            placeholder="paid"
            onChange={(e) => onChange({ toStatus: e.target.value })}
          />
        </Field>
      )}
    </>
  );
}

function BranchFields({
  data,
  onChange,
}: {
  readonly data: WorkflowNodeData;
  readonly onChange: Patch;
}) {
  const cases = data.cases ?? [];
  const setCase = (id: string, patch: { label?: string; match?: string }) =>
    onChange({ cases: cases.map((c) => (c.id === id ? { ...c, ...patch } : c)) });
  return (
    <>
      <Field label="Switch on" hint="A value or {{template}} compared with each case.">
        <TextInput
          className={MONO_CLS}
          value={data.selector ?? ''}
          placeholder={DEFAULT_BRANCH_SELECTOR}
          onChange={(e) => onChange({ selector: e.target.value })}
        />
      </Field>
      <ul className="flex flex-col gap-2" aria-label="Cases">
        {cases.map((c, index) => (
          <li
            key={c.id}
            className={cn(RADIUS_CTRL, 'flex items-end gap-2 border border-edge bg-panel2 p-2')}
          >
            <Field dense label="Name" className="min-w-0 flex-1">
              <TextInput
                value={c.label}
                placeholder={branchCaseLabel(c, index)}
                onChange={(e) => setCase(c.id, { label: e.target.value })}
              />
            </Field>
            <Field dense label="Matches" className="min-w-0 flex-1">
              <TextInput
                className={MONO_CLS}
                value={c.match ?? ''}
                placeholder={c.label || 'value'}
                onChange={(e) => setCase(c.id, { match: e.target.value })}
              />
            </Field>
            <button
              tabIndex={0}
              type="button"
              aria-label={`Remove ${branchCaseLabel(c, index)}`}
              onClick={() => onChange({ cases: cases.filter((other) => other.id !== c.id) })}
              className={cn(
                focusRing,
                RADIUS_CTRL,
                'mb-1 grid size-7 shrink-0 place-items-center text-ink3 hover:bg-badbg hover:text-bad',
              )}
            >
              <XIcon aria-hidden="true" className="size-3.5" />
            </button>
          </li>
        ))}
      </ul>
      <Btn
        variant="ghost"
        icon={<PlusIcon aria-hidden="true" className="size-3.5" />}
        onClick={() =>
          onChange({ cases: [...cases, { id: nextCaseId(cases), label: '', match: '' }] })
        }
      >
        Add case
      </Btn>
      <Hint>A value no case matches leaves through Otherwise.</Hint>
    </>
  );
}

function RunSettings({
  data,
  onChange,
}: {
  readonly data: WorkflowNodeData;
  readonly onChange: Patch;
}) {
  return (
    <InspectorSection title="If it fails">
      <div className="grid grid-cols-2 gap-2">
        <Field label="Retries">
          <select
            className={SELECT_CLS}
            value={String(data.retries ?? 0)}
            onChange={(e) => onChange({ retries: Number(e.target.value) || undefined })}
          >
            {Array.from({ length: MAX_RETRIES + 1 }, (_, n) => (
              <option key={n} value={n}>
                {n === 0 ? 'None' : countOf(n, 'time')}
              </option>
            ))}
          </select>
        </Field>
        <Field label="Then">
          <select
            className={SELECT_CLS}
            value={data.onError ?? 'stop'}
            onChange={(e) =>
              onChange({ onError: e.target.value === 'errorPath' ? 'errorPath' : undefined })
            }
          >
            <option value="stop">Stop the run</option>
            <option value="errorPath">Take the error exit</option>
          </select>
        </Field>
      </div>
    </InspectorSection>
  );
}

/** The settings particular to a step's kind, written straight into its node data. */
export function KindFields({
  node,
  onChange,
}: {
  readonly node: WorkflowNode;
  readonly onChange: Patch;
}) {
  const { data } = node;
  switch (node.type) {
    case 'trigger':
      return <TriggerFields data={data} onChange={onChange} />;
    case 'condition':
      return (
        <Field
          label="Condition"
          hint="A CEL expression on the run's data, e.g. entity.total > 1000. true and false each lead on."
        >
          <TextArea
            rows={3}
            spellCheck={false}
            className={MONO_CLS}
            value={data.expression ?? ''}
            onChange={(e) => onChange({ expression: e.target.value })}
          />
        </Field>
      );
    case 'branch':
      return <BranchFields data={data} onChange={onChange} />;
    case 'action':
      return (
        <>
          <ActionFields data={data} stepId={node.id} onChange={onChange} />
          <RunSettings data={data} onChange={onChange} />
        </>
      );
    case 'delay':
      return (
        <div className="grid grid-cols-[1fr_auto] gap-2">
          <Field
            label="Wait"
            error={delayMilliseconds(data) === null ? 'Enter a positive number' : undefined}
          >
            <TextInput
              inputMode="decimal"
              value={String(data.delayAmount ?? '')}
              onChange={(e) => onChange({ delayAmount: e.target.value })}
            />
          </Field>
          <Field label="Unit">
            <select
              className={SELECT_CLS}
              value={data.delayUnit ?? 's'}
              onChange={(e) =>
                onChange({ delayUnit: DELAY_UNITS.find((u) => u === e.target.value) ?? 's' })
              }
            >
              {DELAY_UNITS.map((unit) => (
                <option key={unit} value={unit}>
                  {DELAY_UNIT_LABELS[unit]}
                </option>
              ))}
            </select>
          </Field>
        </div>
      );
    case 'script':
      return (
        <>
          <Field label="Language">
            <select
              className={SELECT_CLS}
              value={data.scriptLanguage ?? 'js'}
              onChange={(e) =>
                onChange({ scriptLanguage: e.target.value === 'expression' ? 'expression' : 'js' })
              }
            >
              <option value="js">JavaScript</option>
              <option value="expression">CEL expression</option>
            </select>
          </Field>
          <Field label="Code">
            <TextArea
              rows={8}
              spellCheck={false}
              className={MONO_CLS}
              value={data.scriptCode ?? ''}
              onChange={(e) => onChange({ scriptCode: e.target.value })}
            />
          </Field>
          <RunSettings data={data} onChange={onChange} />
        </>
      );
    case 'output':
      return (
        <Field label="Result" hint="Text, or a JSON object the run returns.">
          <TextArea
            rows={4}
            spellCheck={false}
            className={MONO_CLS}
            value={data.result ?? ''}
            onChange={(e) => onChange({ result: e.target.value })}
          />
        </Field>
      );
    case 'note':
      return (
        <Field label="Note">
          <TextArea
            rows={6}
            value={data.text ?? ''}
            onChange={(e) => onChange({ text: e.target.value })}
          />
        </Field>
      );
    default:
      return (
        <Hint>
          This {data.backendType ?? 'logic'} step is edited in linear-erp&apos;s logic editor. It
          can be moved, renamed and connected here, and is saved back unchanged.
        </Hint>
      );
  }
}
