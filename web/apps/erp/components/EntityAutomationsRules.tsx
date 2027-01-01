import { GitForkIcon, PlusIcon, SparklesIcon } from 'lucide-react';
import { Accordion, AccordionItem, chromeText, cn } from '@linearbits/sdk/ui';
import { RECORD_AUTOMATION_KEY } from '@erp/hooks/automationSync';
import { useErpResource } from '@erp-platform/api/useErpResource';
import type { AutomationAccess } from './automationAccess';
import {
  fetchRuleIndex,
  fetchRulePlaces,
  isOwnRule,
  newRulePath,
  ruleState,
  ruleStudioPath,
  sameRecordType,
  type RuleIndexEntry,
  type RulePlace,
} from './automationIndex';
import { ButtonLink } from './ButtonLink';
import { LogicFlowButton } from './LogicFlowButton';
import {
  AutomationList,
  AutomationNote,
  AutomationRead,
  AutomationRow,
  AutomationSection,
  OnOffChip,
} from './EntityAutomationsParts';

export const PLACES_KEY = `${RECORD_AUTOMATION_KEY}places`;

export function RuleRow({ rule }: { readonly rule: RuleIndexEntry }) {
  const state = ruleState(rule);
  return (
    <AutomationRow
      over={rule.when && rule.when !== rule.title ? rule.when : undefined}
      title={rule.title}
      chip={<OnOffChip on={state.on} />}
      note={state.note}
      actions={
        <span className="flex flex-wrap items-center gap-1.5">
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: rule.key,
              title: rule.title,
              subtitle: rule.when || undefined,
            }}
            label={`View logic flow for ${rule.title}`}
            icon={<GitForkIcon className="size-3" aria-hidden="true" />}
          >
            View flow
          </LogicFlowButton>
          <ButtonLink
            size="xs"
            variant="quiet"
            to={ruleStudioPath(rule.key)}
            aria-label={`Open ${rule.title}`}
            icon={<SparklesIcon className="size-3" aria-hidden="true" />}
          >
            Open
          </ButtonLink>
        </span>
      }
    />
  );
}

function FreePlaceRow({ place }: { readonly place: RulePlace }) {
  return (
    <AutomationRow
      title={<span className="font-normal text-ink2">{place.when}</span>}
      actions={
        <ButtonLink
          size="xs"
          variant="quiet"
          to={newRulePath(place.key)}
          aria-label={`Add a rule. ${place.when}`}
          icon={<PlusIcon className="size-3" aria-hidden="true" />}
        >
          Add a rule
        </ButtonLink>
      }
    />
  );
}

/** The rules of the company's own at each moment of a record, and the free places a rule could stand. */
function RulesByPlace({
  own,
  moments,
  actions,
  records,
}: {
  readonly own: readonly RuleIndexEntry[];
  readonly moments: readonly RulePlace[];
  readonly actions: readonly RulePlace[];
  readonly records: string;
}) {
  const byKey = new Map(own.map((rule) => [rule.key, rule]));
  const atMoments = new Set(moments.map((moment) => moment.key));
  const elsewhere = own.filter((rule) => !atMoments.has(rule.key));
  const free = actions.filter((action) => !byKey.has(action.key));
  if (moments.length === 0 && own.length === 0 && free.length === 0) {
    return (
      <AutomationNote>
        {`The app writes ${records} itself, so no rule of your own can stand before them.`}
      </AutomationNote>
    );
  }
  return (
    <>
      {(moments.length > 0 || elsewhere.length > 0) && (
        <AutomationList label="Your own rules">
          {moments.map((moment) => {
            const rule = byKey.get(moment.key);
            return rule ? (
              <RuleRow key={moment.key} rule={rule} />
            ) : (
              <FreePlaceRow key={moment.key} place={moment} />
            );
          })}
          {elsewhere.map((rule) => (
            <RuleRow key={rule.key} rule={rule} />
          ))}
        </AutomationList>
      )}
      {free.length > 0 && (
        <Accordion>
          <AccordionItem title="Before an action" meta={free.length}>
            <AutomationList label="Actions a rule can stand before">
              {free.map((action) => (
                <FreePlaceRow key={action.key} place={action} />
              ))}
            </AutomationList>
          </AccordionItem>
        </Accordion>
      )}
    </>
  );
}

/** Every rule that decides about records of a type: the company's own at each moment, and the built-in ones. */
export function RulesSection({
  entity,
  records,
  access,
}: {
  readonly entity: string;
  /** The records in words: "sales orders". */
  readonly records: string;
  readonly access: AutomationAccess;
}) {
  const rules = useErpResource(`${RECORD_AUTOMATION_KEY}logic:${entity}`, (signal) =>
    fetchRuleIndex(signal, entity),
  );
  const places = useErpResource(access.editRules ? PLACES_KEY : null, fetchRulePlaces);

  return (
    <AutomationSection title="Rules" count={rules.data?.length}>
      <AutomationRead what="Rules" read={rules}>
        {(list) => {
          const own = list.filter(isOwnRule);
          const builtIn = list.filter((rule) => !isOwnRule(rule));
          return (
            <>
              {access.editRules ? (
                <AutomationRead what="Places for a rule" read={places}>
                  {(all) => (
                    <RulesByPlace
                      own={own}
                      records={records}
                      moments={
                        all.records.find((place) => sameRecordType(place.type, entity))?.moments ??
                        []
                      }
                      actions={all.actions.filter((action) =>
                        sameRecordType(action.record, entity),
                      )}
                    />
                  )}
                </AutomationRead>
              ) : own.length === 0 ? (
                <AutomationNote>{`No rules of your own for ${records} yet.`}</AutomationNote>
              ) : (
                <AutomationList label="Your own rules">
                  {own.map((rule) => (
                    <RuleRow key={rule.key} rule={rule} />
                  ))}
                </AutomationList>
              )}
              {builtIn.length > 0 && (
                <>
                  <h4 className={cn(chromeText.xs, 'm-0 font-medium text-ink3')}>Built-in rules</h4>
                  <AutomationList label="Built-in rules">
                    {builtIn.map((rule) => (
                      <RuleRow key={rule.key} rule={rule} />
                    ))}
                  </AutomationList>
                </>
              )}
            </>
          );
        }}
      </AutomationRead>
    </AutomationSection>
  );
}
