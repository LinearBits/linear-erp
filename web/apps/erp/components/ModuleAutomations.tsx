import { useMemo, useState } from 'react';
import { CableIcon, ChevronRightIcon, WorkflowIcon } from 'lucide-react';
import { moduleBackendCodes } from '@linearbits/sdk';
import { Btn } from '@linearbits/sdk/ui';
import {
  fetchDependencies,
  RECORD_AUTOMATION_KEY,
  type DependentWorkflow,
} from '@erp/hooks/automationSync';
import { pluralNoun } from '@erp/kit/actionRules';
import { entityNoun, humanize } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import type { AutomationAccess } from './automationAccess';
import {
  APPROVED_RECORDS,
  connectionsPath,
  fetchApprovalChains,
  fetchRuleIndex,
  fetchRulePlaces,
  isOwnRule,
  sameRecordType,
  workflowDesignerPath,
  type RuleIndexEntry,
} from './automationIndex';
import { ButtonLink } from './ButtonLink';
import { ApprovalChainRow, CHAINS_KEY } from './EntityAutomationsApprovals';
import { LogicFlowButton } from './LogicFlowButton';
import {
  AutomationList,
  AutomationNote,
  AutomationRead,
  AutomationRow,
  AutomationSection,
  OnOffChip,
} from './EntityAutomationsParts';
import { PLACES_KEY, RuleRow } from './EntityAutomationsRules';
import { AutomationsSheet } from './RecordAutomationBar';
import { useRegisteredModules } from './registryContext';

/** The backend codes of an app, and the record types its lists show. */
function useApp(moduleId: string): {
  readonly codes: readonly string[];
  readonly listed: readonly string[];
} {
  const modules = useRegisteredModules();
  return useMemo(() => {
    const app = modules.find((module) => module.id === moduleId);
    return {
      codes: app ? moduleBackendCodes(app) : [moduleId.replaceAll('-', '_')],
      listed: [...new Set((app?.entities ?? []).map((surface) => surface.entity))],
    };
  }, [modules, moduleId]);
}

const recordsOf = (entity: string): string => pluralNoun(entityNoun(entity));

function ruleCount(rules: readonly RuleIndexEntry[], entity: string): string {
  const about = rules.filter((rule) => rule.entities.some((type) => sameRecordType(type, entity)));
  const own = about.filter(isOwnRule).length;
  if (about.length === 0) return 'No rules yet';
  return own > 0
    ? `${countOf(about.length, 'rule')}, ${own} of your own`
    : countOf(about.length, 'built-in rule');
}

async function fetchAppWorkflows(
  codes: readonly string[],
  signal: AbortSignal,
): Promise<DependentWorkflow[]> {
  const found = await Promise.all(codes.map((code) => fetchDependencies('module', code, signal)));
  const byId = new Map(
    found.flatMap((impact) => impact.workflows).map((workflow) => [workflow.workflowId, workflow]),
  );
  return [...byId.values()].sort((a, b) => a.name.localeCompare(b.name));
}

export function ModuleAutomations({
  moduleId,
  access,
}: {
  readonly moduleId: string;
  readonly access: AutomationAccess;
}) {
  const { codes, listed } = useApp(moduleId);
  const [opened, setOpened] = useState<string | null>(null);
  const places = useErpResource(access.rules ? PLACES_KEY : null, fetchRulePlaces);
  const rules = useErpResource(
    access.rules ? `${RECORD_AUTOMATION_KEY}logic:all` : null,
    (signal) => fetchRuleIndex(signal),
  );
  const workflows = useErpResource(
    access.workflows ? `${RECORD_AUTOMATION_KEY}app:${codes.join(',')}` : null,
    (signal) => fetchAppWorkflows(codes, signal),
  );

  const records = useMemo(() => {
    const standing = places.data?.records ?? [];
    const own = standing.filter((place) => codes.includes(place.module)).map((place) => place.type);
    const shown = places.data
      ? listed.filter((type) => standing.some((place) => sameRecordType(place.type, type)))
      : listed;
    return [...new Set([...own, ...shown])].sort((a, b) =>
      recordsOf(a).localeCompare(recordsOf(b)),
    );
  }, [places.data, codes, listed]);

  const appRules = useMemo(
    () =>
      (rules.data ?? [])
        .filter(
          (rule) =>
            codes.includes(rule.module) ||
            rule.entities.some((type) => records.some((entity) => sameRecordType(type, entity))),
        )
        .sort((a, b) => Number(isOwnRule(b)) - Number(isOwnRule(a))),
    [rules.data, codes, records],
  );

  const kinds = records.flatMap((entity) => APPROVED_RECORDS[entity] ?? []);
  const chains = useErpResource(
    access.chains && kinds.length > 0 && (places.data || !access.rules)
      ? `${CHAINS_KEY}${kinds.join(',')}`
      : null,
    (signal) => fetchApprovalChains(signal, kinds),
  );

  return (
    <div className="flex flex-col gap-4">
      <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
        {(access.rules || (access.chains && kinds.length > 0)) && (
          <div className="flex min-w-0 flex-col gap-5">
            {access.rules && (
              <AutomationSection title="Rules" count={rules.data ? appRules.length : undefined}>
                <AutomationRead what="Rules" read={rules}>
                  {() =>
                    appRules.length === 0 ? (
                      <AutomationNote>
                        No rule decides in this app yet. Open a kind of record below to add one.
                      </AutomationNote>
                    ) : (
                      <AutomationList label="Rules">
                        {appRules.map((rule) => (
                          <RuleRow key={rule.key} rule={rule} />
                        ))}
                      </AutomationList>
                    )
                  }
                </AutomationRead>
              </AutomationSection>
            )}
            {access.chains && kinds.length > 0 && (
              <AutomationSection title="Approval chains" count={chains.data?.length}>
                <AutomationRead what="Approval chains" read={chains}>
                  {(list) =>
                    list.length === 0 ? (
                      <AutomationNote>
                        No approval chain covers the records of this app. The built-in rule
                        “Approval routing” says who approves them.
                      </AutomationNote>
                    ) : (
                      <AutomationList label="Approval chains">
                        {list.map((chain) => (
                          <ApprovalChainRow key={chain.id} chain={chain} named />
                        ))}
                      </AutomationList>
                    )
                  }
                </AutomationRead>
              </AutomationSection>
            )}
          </div>
        )}
        <div className="flex min-w-0 flex-col gap-5">
          {access.workflows && (
            <AutomationSection title="Workflows" count={workflows.data?.length}>
              <AutomationRead what="Workflows" read={workflows}>
                {(list) =>
                  list.length === 0 ? (
                    <AutomationNote>
                      No workflow uses this app yet. Open a kind of record below to add one.
                    </AutomationNote>
                  ) : (
                    <AutomationList label="Workflows">
                      {list.map((workflow) => (
                        <AutomationRow
                          key={workflow.workflowId}
                          title={workflow.name}
                          chip={<OnOffChip on={workflow.enabled} />}
                          note={workflow.inPublished ? '' : 'Not published yet'}
                          actions={
                            <span className="flex flex-wrap items-center gap-1.5">
                              <LogicFlowButton
                                target={{
                                  kind: 'workflow',
                                  id: workflow.workflowId,
                                  title: workflow.name,
                                }}
                                label={`View flow for ${workflow.name}`}
                              >
                                View flow
                              </LogicFlowButton>
                              <ButtonLink
                                size="xs"
                                variant="quiet"
                                to={workflowDesignerPath(workflow.workflowId)}
                                aria-label={`Open ${workflow.name}`}
                                icon={<WorkflowIcon className="size-3" aria-hidden="true" />}
                              >
                                Open
                              </ButtonLink>
                            </span>
                          }
                        />
                      ))}
                    </AutomationList>
                  )
                }
              </AutomationRead>
            </AutomationSection>
          )}
          <AutomationSection
            title="By record"
            count={places.data || !access.rules ? records.length : undefined}
          >
            {access.rules && places.data === undefined ? (
              <AutomationRead what="The records of this app" read={places}>
                {() => null}
              </AutomationRead>
            ) : records.length === 0 ? (
              <AutomationNote>
                This app keeps no records a rule or a workflow can act on.
              </AutomationNote>
            ) : (
              <>
                <AutomationNote>
                  Open one to see each moment of its life, and to add a rule or a workflow.
                </AutomationNote>
                <AutomationList label="Records of this app">
                  {records.map((entity) => (
                    <AutomationRow
                      key={entity}
                      title={humanize(recordsOf(entity))}
                      note={rules.data ? ruleCount(rules.data, entity) : ''}
                      actions={
                        <Btn
                          size="xs"
                          variant="ghost"
                          aria-label={`Open automations for ${recordsOf(entity)}`}
                          icon={
                            <ChevronRightIcon
                              className="size-3 rtl:-scale-x-100"
                              aria-hidden="true"
                            />
                          }
                          onClick={() => setOpened(entity)}
                        >
                          Open
                        </Btn>
                      }
                    />
                  ))}
                </AutomationList>
              </>
            )}
          </AutomationSection>
        </div>
      </div>
      {access.workflows && (
        <div className="flex items-center border-t border-border-muted pt-3">
          <ButtonLink
            size="sm"
            variant="quiet"
            to={connectionsPath(codes[0] ?? moduleId)}
            icon={<CableIcon className="size-3.5" aria-hidden="true" />}
          >
            Show in Connections
          </ButtonLink>
        </div>
      )}
      {opened && <AutomationsSheet entity={opened} onClose={() => setOpened(null)} />}
    </div>
  );
}
