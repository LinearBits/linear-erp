import { useMemo } from 'react';
import { BookOpenIcon } from 'lucide-react';
import { Navigate, useNavigate } from 'react-router-dom';
import { Btn, chromeText, cn, EmptyState, Notice } from '@linearbits/sdk/ui';
import { ruleStudioPath } from '@erp/components/automationIndex';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as PartFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { NoMatches, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { useReviewResource } from '@erp/components/useReviewResource';
import { RefreshButton } from '@erp/components/RefreshButton';
import { useModuleTitle } from '@erp/components/registryContext';
import { Segments, type SegmentOption } from '@erp/components/Segments';
import { erpModulePath } from '@erp/erpPaths';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { countOf } from '@erp/kit/format';
import { FilterSelect } from '../components/FilterSelect';
import { RuleRow } from '../components/RuleParts';
import { useAutomationChangeSync } from '../lib/automationCatalog';
import { groupByApp, OWN_TABLES_TITLE, ruleAppTitle, type LogicRule } from '../lib/logicCatalog';
import { fetchLogicCatalog, LOGIC_CATALOG_KEY, refreshRules } from '../lib/logicStudio';
import { listPendingRuleChanges, PENDING_RULES_KEY } from '../lib/logicStudioApproval';
import { newRuleState, type NewRule } from '../lib/newRule';
import { countRules, filterRules, type RuleShow } from '../lib/ruleStanding';
import { CreateCustomTableSheet } from './CreateCustomTableSheet';
import { LogicAddRuleSheet } from './LogicAddRuleSheet';
import { RuleCatalogGate } from './RuleCatalogGate';
import { useRuleAccess } from './useRuleAccess';

const SHOWS: readonly RuleShow[] = ['own', 'erp', 'draft'];
const SHOW_LABELS: Readonly<Record<RuleShow, string>> = {
  '': 'All',
  own: 'Yours',
  erp: 'Standard',
  draft: 'Not published',
};

/** `?new=` words that choose no place: a rule anywhere, one as a tree, a table for workflows. */
const ANYWHERE = 'rule';
const AS_TREE = 'tree';
const FOR_WORKFLOWS = 'custom';

const NO_RULES: readonly LogicRule[] = [];

/**
 * `/erp/workflow/logic`: every business rule by app, when it is asked and
 * whose version decides. A rule of the company's own is added here;
 * `?new=<place>` opens the sheet for it, with the place chosen.
 */
export default function LogicCatalogPage() {
  const navigate = useNavigate();
  const may = useRuleAccess();
  const moduleTitle = useModuleTitle();
  const [show, setShow] = useQueryParam<RuleShow>('show', '', { allowed: SHOWS });
  const [app, setApp] = useQueryParam('app', '');
  const [onlyWaiting, setOnlyWaiting] = useQueryParam('waiting', '', { allowed: ['1'] });
  const [query, setQuery] = useQueryText('q');
  const [ruleKey] = useQueryParam('rule', '');
  const [adding, setAdding] = useQueryParam('new', '');
  const catalog = useReviewResource(LOGIC_CATALOG_KEY, fetchLogicCatalog);
  const pending = useReviewResource(PENDING_RULES_KEY, listPendingRuleChanges);
  useAutomationChangeSync(refreshRules);

  const rules = catalog.data ?? NO_RULES;
  const waiting = useMemo(
    () => new Set(pending.data?.map((change) => change.ruleKey)),
    [pending.data],
  );
  const apps = useMemo(() => groupByApp(rules, moduleTitle), [rules, moduleTitle]);
  const scoped = useMemo(
    () =>
      rules.filter(
        (rule) => (!app || rule.module === app) && (!onlyWaiting || waiting.has(rule.key)),
      ),
    [rules, app, onlyWaiting, waiting],
  );
  const groups = useMemo(
    () => groupByApp(filterRules(scoped, show, query, ruleAppTitle(moduleTitle)), moduleTitle),
    [scoped, show, query, moduleTitle],
  );
  const pendingError = pending.lastError ?? pending.error;

  if (ruleKey) return <Navigate to={ruleStudioPath(ruleKey)} replace />;

  const shows: readonly SegmentOption<RuleShow>[] = (['', ...SHOWS] as const).map((value) => ({
    value,
    label: SHOW_LABELS[value],
    count: countRules(scoped, value),
  }));
  const stopAdding = () => setAdding('');
  const write = (key: string, rule: NewRule) =>
    void navigate(ruleStudioPath(key), { state: newRuleState(rule) });
  const reload = () => {
    catalog.reload();
    pending.reload();
  };

  return (
    <ErpPage
      size="default"
      icon={BookOpenIcon}
      eyebrow="Workflows"
      title="Business rules"
      description="What the ERP asks before it saves, prices or allows something, and what it answers. Change a standard rule, or add one of your own."
      actions={
        <RefreshButton
          loading={catalog.loading || pending.loading}
          onClick={reload}
          updatedAt={[catalog.updatedAt, pending.updatedAt]}
        />
      }
    >
      <ErpStack>
        {waiting.size > 0 && (
          <Notice
            compact
            badge="Waiting"
            badgeTone="warning"
            title={`${countOf(waiting.size, 'change')} ${waiting.size === 1 ? 'waits' : 'wait'} for approval`}
            description="What decides now keeps deciding until then."
            actions={
              <ButtonLink size="xs" to={erpModulePath('workflow', 'logic-changes')}>
                See what waits
              </ButtonLink>
            }
          />
        )}
        {adding && !may.edit && (
          <Notice
            compact
            badge="Not allowed"
            badgeTone="warning"
            title="Your role does not let you add rules"
            description="Ask an administrator for the permission to edit business rules."
          />
        )}
        {pendingError && (
          <PartFailed
            quiet
            what="the changes that wait for approval"
            error={pendingError}
            onRetry={pending.reload}
          />
        )}
        <ErpToolbar
          label="Find rules"
          sticky
          print="params"
          start={
            <>
              <SearchField
                label="Search rules"
                printLabel="Search"
                placeholder="Name, tag or field"
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                className="w-full sm:w-64"
                slashFocus
              />
              <Segments<RuleShow>
                label="Which rules"
                options={shows}
                value={show}
                onChange={setShow}
              />
              <FilterSelect
                label="App"
                everything="All apps"
                current="This app"
                options={[
                  ...new Map(
                    apps.flatMap((group) =>
                      group.rules.map((rule) => [rule.module, group.title] as const),
                    ),
                  ).entries(),
                ]}
                value={app}
                onChange={(next) => setApp(next || null)}
              />
              {(pending.data || onlyWaiting) && (
                <ErpSwitch
                  label="Awaiting approval"
                  checked={onlyWaiting === '1'}
                  onChange={(next) => setOnlyWaiting(next ? '1' : null)}
                />
              )}
            </>
          }
          end={
            may.edit && (
              <span data-print="hide" className="flex flex-wrap items-center gap-2">
                <Btn variant="ghost" onClick={() => setAdding(FOR_WORKFLOWS, { push: true })}>
                  New table for workflows
                </Btn>
                <NewButton label="Add a rule" onClick={() => setAdding(ANYWHERE, { push: true })} />
              </span>
            )
          }
        />
        <RuleCatalogGate catalog={catalog}>
          {rules.length === 0 ? (
            <EmptyState
              className="py-10"
              icon={<BookOpenIcon />}
              title="No business rules"
              hint="The apps that are turned on ask none yet."
            />
          ) : onlyWaiting && !pending.data ? (
            pendingError ? null : (
              <p role="status">Checking pending changes…</p>
            )
          ) : groups.length === 0 ? (
            <NoMatches
              query={query}
              {...(query.trim()
                ? {}
                : {
                    title:
                      app || onlyWaiting
                        ? 'No matching rules'
                        : `No rule under “${SHOW_LABELS[show]}”`,
                  })}
              hint="Try other words, or look at all rules."
              clearLabel="Clear filters"
              onClear={() => {
                setQuery('');
                setShow('');
                setApp(null);
                setOnlyWaiting(null);
              }}
            />
          ) : (
            groups.map((group) => (
              <ErpSection
                key={group.title}
                id={`rules-${group.rules[0]?.module ?? ''}`}
                title={group.title}
                count={group.rules.length}
              >
                {group.title === OWN_TABLES_TITLE && (
                  <p className={cn(chromeText.xs, 'm-0 px-3 py-2 text-ink3')}>
                    They decide only where a workflow asks them.
                  </p>
                )}
                <ul
                  aria-label={`${group.title}: rules`}
                  className="m-0 list-none divide-y divide-edge p-0"
                >
                  {group.rules.map((rule) => (
                    <RuleRow key={rule.key} rule={rule} waiting={waiting.has(rule.key)} />
                  ))}
                </ul>
              </ErpSection>
            ))
          )}
        </RuleCatalogGate>
      </ErpStack>
      {may.edit && adding === FOR_WORKFLOWS && catalog.data && (
        <CreateCustomTableSheet
          takenKeys={new Set(rules.map((rule) => rule.key))}
          onCreate={write}
          onClose={stopAdding}
        />
      )}
      {may.edit && adding !== '' && adding !== FOR_WORKFLOWS && (
        <LogicAddRuleSheet
          key={adding}
          place={adding === ANYWHERE || adding === AS_TREE ? '' : adding}
          startShape={adding === AS_TREE ? 'tree' : 'table'}
          rules={rules}
          onAdd={write}
          onOpenRule={(key) => void navigate(ruleStudioPath(key))}
          onClose={stopAdding}
        />
      )}
    </ErpPage>
  );
}
