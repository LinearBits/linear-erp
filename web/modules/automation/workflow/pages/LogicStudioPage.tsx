import { useState } from 'react';
import { FileQuestionIcon, SlidersIcon } from 'lucide-react';
import { Navigate, useLocation } from 'react-router-dom';
import { EmptyState } from '@linearbits/sdk/ui';
import { ruleName } from '@erp/components/automationWords';
import { fetchRulePlaces, ruleStudioPath } from '@erp/components/automationIndex';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { RecordLoadFailed } from '@erp/components/RecordLoadFailed';
import { ConfirmDialog } from '@erp/components/Sheet';
import { erpModulePath } from '@erp/erpPaths';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ReadGate } from '../components/ReadGate';
import { isCustomRule, isHookRule } from '../lib/logicCatalog';
import { fetchLogicCatalog, LOGIC_CATALOG_KEY } from '../lib/logicStudio';
import { placeWhen, readNewRule } from '../lib/newRule';
import { fetchTableRule, RULE_PLACES_KEY, tableRuleKey } from '../lib/ruleGuide';
import { ruleWhen } from '../lib/ruleStanding';
import { LogicRuleStudio, STUDIO_TABS, type StudioTab } from './LogicRuleStudio';
import { RuleCatalogGate } from './RuleCatalogGate';

const rulesPath = (query = '') => `${erpModulePath('workflow', 'logic')}${query}`;

const allRules = () => ({ to: rulesPath(), label: 'All rules' });

function NoSuchRule() {
  const back = allRules();
  return (
    <EmptyState
      className="py-10"
      icon={<FileQuestionIcon />}
      title="This rule was not found"
      hint="It may have been deleted, belong to another company, or its app is turned off."
      action={<ButtonLink to={back.to}>{back.label}</ButtonLink>}
    />
  );
}

/** One rule by its key, or the place a new one is about to stand. Mount it anew for another rule. */
function RulePage({
  ruleKey,
  onDirty,
}: {
  readonly ruleKey: string;
  readonly onDirty: (dirty: boolean) => void;
}) {
  const { state } = useLocation();
  // The tabs write the address, which drops what came with the link.
  const [newRule] = useState(() => readNewRule(state));
  const [tab, setTab] = useQueryParam<StudioTab>('tab', 'tables', { allowed: STUDIO_TABS });
  const catalog = useErpResource(LOGIC_CATALOG_KEY, fetchLogicCatalog);
  const listed = catalog.data?.find((rule) => rule.key === ruleKey);
  const unlistedHook = catalog.data !== undefined && !listed && isHookRule(ruleKey);
  const places = useErpResource(unlistedHook ? RULE_PLACES_KEY : null, fetchRulePlaces);
  const placed = placeWhen(places.data, ruleKey);
  const starts = placed !== '' || (isCustomRule(ruleKey) && newRule !== null);

  if (listed || starts) {
    return (
      <LogicRuleStudio
        ruleKey={ruleKey}
        title={listed?.title || newRule?.name || 'New rule'}
        when={listed ? ruleWhen(listed) : placed || 'When a workflow asks it'}
        description={listed?.description ?? ''}
        newRule={newRule}
        tab={tab}
        onTab={(next) => setTab(next, { push: true })}
        onDirty={onDirty}
      />
    );
  }
  return (
    <ErpPage
      size="full"
      icon={SlidersIcon}
      eyebrow="Business rules"
      title={ruleName(ruleKey)}
      actions={<ButtonLink to={rulesPath()}>All rules</ButtonLink>}
    >
      <RuleCatalogGate catalog={catalog}>
        <ReadGate
          read={places}
          ready={!unlistedHook || places.data !== undefined}
          what="where a rule can stand"
        >
          <NoSuchRule />
        </ReadGate>
      </RuleCatalogGate>
    </ErpPage>
  );
}

/** Goes to the rule a stored table belongs to: record links know a table only by its id. */
function TableRule({ tableId }: { readonly tableId: string }) {
  const rule = useErpResource(tableRuleKey(tableId), (signal) => fetchTableRule(tableId, signal));
  if (rule.data) return <Navigate to={ruleStudioPath(rule.data)} replace />;
  return (
    <ErpPage size="full" icon={SlidersIcon} eyebrow="Business rules" title="Decision table">
      {rule.error ? (
        <RecordLoadFailed noun="decision table" record={rule} back={allRules()} />
      ) : (
        <ReadGate read={rule} ready={rule.data !== undefined} what="the decision table">
          <NoSuchRule />
        </ReadGate>
      )}
    </ErpPage>
  );
}

/**
 * `/erp/workflow/logic-studio`: writes one business rule (`?rule=<key>`, or
 * `?id=<decision table>`). A link to add a rule (`?new=<place>`) and one
 * without a rule go to the list of rules.
 */
export default function LogicStudioPage() {
  const [ruleKey, setRuleKey] = useQueryParam('rule', '');
  const [tableId] = useQueryParam('id', '');
  const [newPlace] = useQueryParam('new', '');
  const [open, setOpen] = useState(ruleKey);
  const [dirty, setDirty] = useState(false);
  // A link to another rule stays on this page, which nothing else asks about.
  const leaving = open !== ruleKey;
  if (leaving && !dirty) setOpen(ruleKey);

  if (open) {
    return (
      <>
        <RulePage key={open} ruleKey={open} onDirty={setDirty} />
        <ConfirmDialog
          open={leaving && dirty}
          title="Discard changes?"
          body="What you changed in this rule is not saved."
          confirmLabel="Discard changes"
          cancelLabel="Keep editing"
          onConfirm={() => setOpen(ruleKey)}
          onClose={() => setRuleKey(open)}
        />
      </>
    );
  }
  if (tableId) return <TableRule key={tableId} tableId={tableId} />;
  const query = newPlace ? `?${new URLSearchParams({ new: newPlace }).toString()}` : '';
  return <Navigate to={rulesPath(query)} replace />;
}
