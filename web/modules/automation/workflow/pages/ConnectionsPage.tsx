import { useMemo, useState, type ReactNode } from 'react';
import { CableIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, RADIUS_SHELL, Skeleton } from '@linearbits/sdk/ui';
import { LoadFailed as PartFailed } from '@erp/components/CommerceBlocks';
import {
  AutomationList,
  AutomationNote,
  AutomationSection,
} from '@erp/components/EntityAutomationsParts';
import { RuleRow } from '@erp/components/EntityAutomationsRules';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { useModuleTitle } from '@erp/components/registryContext';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { countOf, formatCount, formatList, showingOf } from '@erp/kit/format';
import { matchTerms } from '@erp/kit/termSearch';
import { ConnectedAppSection } from '../components/ConnectedAppSection';
import { ActingWorkflow } from '../components/ConnectedHappenings';
import type { ConnectionsView } from '../components/ConnectedRecordDetails';
import { FilterSelect } from '../components/FilterSelect';
import { findConnections, isKindOfRecord, type ConnectedApp } from '../lib/connections';
import { startKindOf } from '../lib/startEvents';
import type { WorkflowRow } from '../lib/workflowList';
import { useConnections } from './useConnections';

const NO_WORKFLOWS: readonly WorkflowRow[] = [];

/** Workflows that belong to no record above, with what starts each. */
function WorkflowGroup({
  title,
  note,
  workflows,
}: {
  readonly title: string;
  readonly note: string;
  readonly workflows: readonly WorkflowRow[];
}): ReactNode {
  if (workflows.length === 0) return null;
  return (
    <AutomationSection title={title} count={workflows.length}>
      <AutomationNote>{note}</AutomationNote>
      <ul
        aria-label={title}
        className={cn(
          RADIUS_SHELL,
          'm-0 flex list-none flex-col gap-1.5 border border-edge bg-panel px-3 py-2',
        )}
      >
        {workflows.map((workflow) => (
          <ActingWorkflow key={workflow.id} workflow={workflow} note={workflow.starts} />
        ))}
      </ul>
    </AutomationSection>
  );
}

const waitsForAnEvent = ({ trigger }: WorkflowRow) =>
  trigger !== '' && ['record', 'event'].includes(startKindOf(trigger));

/** Which records are opened: the one the address names, and those opened by hand. */
function useOpened() {
  const [asked, setAsked] = useQueryParam('record', '');
  const [linked] = useState(asked);
  const [opened, setOpened] = useState<ReadonlySet<string>>(() => new Set(asked ? [asked] : []));
  const toggle = (id: string) => {
    const next = new Set(opened);
    if (!next.delete(id)) next.add(id);
    setOpened(next);
    if (next.has(id)) setAsked(id);
    else if (asked === id) setAsked(null);
  };
  const collapse = () => {
    setOpened(new Set());
    setAsked(null);
  };
  return { opened, linked, toggle, collapse } as const;
}

/** `/erp/workflow/connections`: what happens by itself in every app, record by record. */
export default function ConnectionsPage() {
  const appTitle = useModuleTitle();
  const read = useConnections();
  const { access, connections, failures, ready } = read;
  const [query, setQuery] = useQueryText('q');
  const [app, setApp] = useQueryParam('app', '');
  const [coverage, setCoverage] = useQueryParam('coverage', '', {
    allowed: ['used', 'unused', 'approval'],
  });
  const { opened, linked, toggle, collapse } = useOpened();

  const inApp = useMemo(
    () => (candidate: ConnectedApp) =>
      !app || candidate.modules.includes(app) || candidate.title === appTitle(app),
    [app, appTitle],
  );
  const found = useMemo(() => {
    const matches = findConnections(connections.apps, query, inApp);
    if (!coverage) return matches;
    return matches.flatMap(({ app, records }) => {
      const active = new Set(app.records.slice(0, app.used));
      const selected = records.filter(({ record }) => {
        if (!isKindOfRecord(record)) return false;
        if (coverage === 'approval') return record.chains.length > 0;
        return active.has(record) === (coverage === 'used');
      });
      return selected.length ? [{ app, records: selected }] : [];
    });
  }, [connections.apps, inApp, query, coverage]);
  const searching = query.trim() !== '';
  const total = connections.apps.flatMap(({ records }) => records.filter(isKindOfRecord)).length;
  const used = connections.apps.flatMap((each) =>
    each.records.slice(0, each.used).filter(isKindOfRecord),
  ).length;
  const listed = found.flatMap(({ records }) =>
    records.filter(({ record }) => isKindOfRecord(record)),
  ).length;
  const complete = failures.length === 0;
  const view: ConnectionsView = {
    access,
    workflows: read.workflows,
    complete,
  };

  const matches = matchTerms(query);
  const loose = (workflows: readonly WorkflowRow[]) =>
    app || coverage ? NO_WORKFLOWS : workflows.filter(({ name, starts }) => matches(name, starts));
  const byHand = loose(connections.workflows);
  const paused = loose(connections.paused);
  const tables = app || coverage ? [] : connections.rules.filter(({ title }) => matches(title));

  const whole = searching || app !== '' || coverage !== '';
  const active = whole ? found : found.filter(({ app: each }) => each.used > 0);
  const idle = whole ? [] : found.filter(({ app: each }) => each.used === 0);
  const unseen = [!access.rules && 'rules', !access.chains && 'approval chains'].filter(
    (kind) => kind !== false,
  );
  const showAll = () => {
    setQuery('');
    setApp(null);
    setCoverage(null);
  };
  const section = (heading: 'h2' | 'h3') => (each: (typeof found)[number]) => (
    <ConnectedAppSection
      key={each.app.title}
      found={each}
      whole={whole}
      view={view}
      opened={opened}
      linked={linked}
      heading={heading}
      onToggle={toggle}
    />
  );

  return (
    <ErpPage
      size="default"
      icon={CableIcon}
      eyebrow="Workflows"
      title="Connections"
      description="What happens by itself in your business. A rule decides before something is saved, a workflow acts afterwards, and an approval chain says who has to agree."
      actions={
        <RefreshButton loading={read.loading} onClick={read.reload} updatedAt={read.updatedAt} />
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Find connections"
          sticky
          stickyFrom="lg"
          print="params"
          start={
            <>
              <SearchField
                label="Search records, apps and what happens"
                printLabel="Search"
                placeholder="Try “order confirmed”"
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                className="w-full max-w-sm"
                slashFocus
              />
              <FilterSelect
                label="App"
                everything="All apps"
                value={app}
                current={app && appTitle(app)}
                options={connections.apps
                  .map(
                    ({ modules, title }) =>
                      [
                        modules.find((module) => module === app) ?? modules[0] ?? '',
                        title,
                      ] as const,
                  )
                  .filter(([module]) => module !== '')}
                onChange={(next) => setApp(next || null)}
              />
              <FilterSelect
                label="Record coverage"
                everything="All records"
                value={coverage}
                current={coverage}
                options={[
                  ['used', 'In use'],
                  ['unused', 'No visible connections'],
                  ...(access.chains ? [['approval', 'Approval chains'] as const] : []),
                ]}
                onChange={(next) =>
                  setCoverage(
                    next === 'used' || next === 'unused' || next === 'approval' ? next : null,
                  )
                }
              />
              {opened.size > 0 && (
                <Btn variant="quiet" onClick={collapse}>
                  Collapse all
                </Btn>
              )}
            </>
          }
          end={
            ready &&
            total > 0 && (
              <span role="status" className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                {whole
                  ? showingOf(listed, total, 'kind of record', 'kinds of record')
                  : `${formatCount(used)} of ${countOf(total, 'kind of record', 'kinds of record')} in use`}
              </span>
            )
          }
        />
        {!read.nothingRead &&
          failures.map(({ what, error, retry }) => (
            <PartFailed key={what} quiet what={what} error={error} onRetry={retry} />
          ))}
        {ready && read.nothingRead && failures[0] ? (
          <LoadFailed
            title="Connections could not be loaded"
            error={failures[0].error}
            onRetry={read.reload}
          />
        ) : !ready ? (
          <div role="status" aria-label="Loading connections" className="flex flex-col gap-3">
            {Array.from({ length: 6 }, (_, i) => (
              <Skeleton key={i} className={cn(RADIUS_SHELL, 'h-16')} />
            ))}
          </div>
        ) : found.length + byHand.length + paused.length + tables.length === 0 ? (
          whole ? (
            <NoMatches
              query={query}
              {...(searching
                ? {}
                : { title: coverage ? 'No matching records' : 'Nothing is known about this app' })}
              hint="Try the name of a record, or what happens to it."
              onClear={showAll}
            />
          ) : (
            <EmptyState
              icon={<CableIcon />}
              title="No app keeps records yet"
              hint="Turn on an app in Settings. Its records show here with what acts on them."
            />
          )
        ) : (
          <>
            {active.map(section('h2'))}
            <WorkflowGroup
              title="About no kind of record"
              note="Started by hand, on a schedule or by another system."
              workflows={byHand}
            />
            {tables.length > 0 && (
              <AutomationSection title="Tables of your own" count={tables.length}>
                <AutomationNote>Workflows look answers up in them.</AutomationNote>
                <AutomationList label="Tables of your own">
                  {tables.map((rule) => (
                    <RuleRow key={rule.key} rule={rule} />
                  ))}
                </AutomationList>
              </AutomationSection>
            )}
            <WorkflowGroup
              title="For apps that are turned off"
              note={
                paused.every(waitsForAnEvent)
                  ? 'Nothing starts them while the app is off.'
                  : 'Nothing happens in an app that is off, so its events do not start them. A schedule, a person or another system still does.'
              }
              workflows={paused}
            />
            {idle.length > 0 && (
              <section aria-label="Other apps" className="flex flex-col gap-2">
                <h2 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
                  {complete ? 'Nothing connected yet' : 'Other apps'}
                </h2>
                <div
                  className={cn(
                    RADIUS_SHELL,
                    'divide-y divide-edge border border-edge bg-panel [&>*]:px-3 [&>*]:py-2',
                  )}
                >
                  {idle.map(section('h3'))}
                </div>
              </section>
            )}
          </>
        )}
        {ready && unseen.length > 0 && (
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            {`Your role does not let you see ${formatList(unseen, 'or')}, so they are not listed here.`}
          </p>
        )}
      </ErpStack>
    </ErpPage>
  );
}
