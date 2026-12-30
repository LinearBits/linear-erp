import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  LayoutDashboardIcon,
  LayoutGridIcon,
  ListIcon,
  LockIcon,
  ShieldCheckIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount, formatList } from '@erp/kit/format';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { matchTerms } from '@erp/kit/termSearch';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { SelectField } from '../components/SelectField';
import {
  ErpEmpty,
  ErpGrid,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  ViewToggle,
} from '@erp/components/PageKit';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments, type SegmentOption } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import { useListCursor } from '@erp/components/pageKeys';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { AdvisorCard, AdvisorRows, SEVERITY_TONE } from '../components/AdvisorCards';
import { ADVISOR_SEVERITIES, countBySeverity, type AdvisorSeverity } from '../lib/advisors';
import { useAdvisors } from '../hooks/useAdvisors';

type SeverityFilter = AdvisorSeverity | 'all';

const SEVERITY_FILTERS: readonly SeverityFilter[] = [
  'all',
  ...ADVISOR_SEVERITIES.map((s) => s.value),
];

const VIEW_MODES = ['cards', 'list'] as const;
type FindingsView = (typeof VIEW_MODES)[number];

const VIEW_OPTIONS = [
  { value: 'cards', label: 'Cards', icon: LayoutGridIcon },
  { value: 'list', label: 'List', icon: ListIcon },
] as const satisfies readonly { value: FindingsView; label: string; icon: typeof ListIcon }[];

const CARD_MIN = '26rem';

function LoadingBody() {
  return (
    <ErpStack>
      <KpiStripSkeleton count={4} />
      <ErpGrid min={CARD_MIN} role="status" aria-label="Running the checks">
        {Array.from({ length: 4 }, (_, i) => (
          <Skeleton key={i} className="h-40" />
        ))}
      </ErpGrid>
    </ErpStack>
  );
}

/** `/erp/dashboard/advisors`: rule-based checks across the workspace, most severe first. */
export default function AdvisorsPage() {
  const navigate = useNavigate();
  const [filter, setFilterParam] = useQueryParam<SeverityFilter>('severity', 'all', {
    allowed: SEVERITY_FILTERS,
  });
  const advisors = useAdvisors();
  const [view, setView] = useViewMode<FindingsView>(VIEW_MODES, 'cards');
  const [examples, setExamples] = useScreenPref<boolean>('examples', true);
  const [query, setQuery] = useState('');
  const run = advisors.data;
  const areas = useMemo(() => [...new Set(run?.findings.map((finding) => finding.area))], [run]);
  const [area, setArea] = useQueryParam<string>('area', '');
  const results = useMemo(() => {
    const matches = matchTerms(query);
    return (run?.findings ?? []).filter(
      (finding) =>
        (!area || finding.area === area) &&
        matches(
          finding.title,
          finding.description,
          finding.area,
          ...finding.samples.map((sample) => sample.label),
        ),
    );
  }, [area, query, run]);
  const counts = countBySeverity(results);
  const shown = results.filter((finding) => filter === 'all' || finding.severity === filter);
  const { rowProps } = useListCursor(shown, (finding) => finding.id, {
    onOpen: (finding) => void navigate(finding.link.to),
  });

  const setFilter = (next: SeverityFilter) => setFilterParam(next, { push: true });

  const total = run?.findings.length ?? 0;
  const filterNoun = ADVISOR_SEVERITIES.find((s) => s.value === filter)?.noun ?? 'findings';
  const options: SegmentOption<SeverityFilter>[] = [
    { value: 'all', label: 'All', count: results.length },
    ...ADVISOR_SEVERITIES.map((s) => ({
      value: s.value,
      label: s.label,
      count: counts[s.value],
      tone: SEVERITY_TONE[s.value],
    })),
  ];

  let body;
  if (advisors.pending) {
    body = <LoadingBody />;
  } else if (advisors.checks.length === 0) {
    body = (
      <EmptyState
        className="py-12"
        icon={<LockIcon />}
        title="No checks for your role"
        hint="Advisors look at stock, invoices, payroll, contracts and approvals. Your role can see none of them in this workspace."
        action={
          <ButtonLink
            to={erpModulePath('dashboard')}
            icon={<LayoutDashboardIcon aria-hidden="true" className="size-3.5" />}
          >
            Back to the dashboard
          </ButtonLink>
        }
      />
    );
  } else if (run) {
    body = (
      <ErpStack>
        <KpiRow label="Advisor summary">
          <StatTile
            label="Critical"
            value={formatCount(counts.critical)}
            hint={counts.critical > 0 ? 'Fix these first' : 'Nothing critical'}
            tone={counts.critical > 0 ? 'bad' : 'neutral'}
          />
          <StatTile
            label="Warnings"
            value={formatCount(counts.warning)}
            hint={counts.warning > 0 ? 'Worth a look this week' : 'No warnings'}
            tone={counts.warning > 0 ? 'warn' : 'neutral'}
          />
          <StatTile
            label="Suggestions"
            value={formatCount(counts.info)}
            hint="Keeps the work moving"
          />
          <StatTile
            label="Checks run"
            value={`${formatCount(run.ran)} / ${formatCount(advisors.checks.length)}`}
            hint={
              run.failed.length > 0
                ? `${formatCount(run.failed.length)} could not run`
                : run.ran < advisors.checks.length
                  ? 'The rest are off or locked for your role'
                  : 'Every check answered'
            }
            tone={run.failed.length > 0 ? 'warn' : 'good'}
          />
        </KpiRow>

        {run.failed.length > 0 && (
          <p
            role="status"
            className={cn(chromeText.sm, 'rounded-[var(--radius)] bg-warnbg px-3 py-2 text-warn')}
          >
            Could not check {formatList(run.failed.map((f) => f.title.toLowerCase()))}. Refresh to
            try again.
          </p>
        )}

        {total > 0 && (
          <ErpToolbar
            label="Findings controls"
            sticky
            print="params"
            start={
              <>
                <SearchField
                  label="Search findings"
                  placeholder="Find a check or example"
                  value={query}
                  onChange={setQuery}
                  onClear={() => setQuery('')}
                  slashFocus
                  className="w-full sm:max-w-56"
                />
                <SelectField
                  label="Business area"
                  hideLabel
                  value={area}
                  onChange={(value) => setArea(value, { push: true })}
                  className="w-auto"
                  options={[
                    { value: '', label: 'All areas' },
                    ...areas.map((value) => ({ value, label: value })),
                    ...(area && !areas.some((value) => value === area)
                      ? [{ value: area, label: area }]
                      : []),
                  ]}
                />
                <Segments label="Severity" options={options} value={filter} onChange={setFilter} />
              </>
            }
            end={
              <>
                {view === 'cards' && (
                  <ErpSwitch
                    label="Show examples"
                    checked={examples}
                    onChange={setExamples}
                    data-print="hide"
                  />
                )}
                <ViewToggle
                  label="Show findings as"
                  options={VIEW_OPTIONS}
                  value={view}
                  onChange={setView}
                />
                <ReportCsvButton
                  title="Advisor findings"
                  header={['Area', 'Severity', 'Finding', 'Affected', 'Description']}
                  rows={() =>
                    shown.map((f) => [f.area, f.severity, f.title, f.countLabel, f.description])
                  }
                  disabled={shown.length === 0}
                />
              </>
            }
          />
        )}

        {total === 0 ? (
          <ErpEmpty
            className="py-7"
            icon={<ShieldCheckIcon />}
            title={run.failed.length || !run.ran ? 'Checks incomplete' : 'All clear'}
            hint={`${countOf(run.ran, 'check')} ran and found nothing to act on. Advisors re-check whenever you open this page.`}
            action={
              <Btn variant="ghost" onClick={advisors.reload} loading={advisors.loading}>
                Check again
              </Btn>
            }
          />
        ) : shown.length === 0 ? (
          <NoMatches
            icon={<ShieldCheckIcon />}
            title={area || query.trim() ? 'No matching findings' : `No ${filterNoun}`}
            hint={
              area || query.trim()
                ? 'Try another search or area.'
                : 'Pick another severity to see the rest.'
            }
            onClear={() => {
              setQuery('');
              setArea(null);
              setFilter('all');
            }}
            clearLabel="Show all"
            focusAfterClear='[role="group"][aria-label="Severity"] [aria-pressed="true"]'
          />
        ) : (
          <PanelBoundary what="the findings" resetKeys={[run, filter, view]}>
            {view === 'list' ? (
              <div className="rounded-[var(--radius)] border border-edge bg-panel p-1.5">
                <AdvisorRows findings={shown} detailed rowProps={rowProps} />
              </div>
            ) : (
              <ErpGrid min={CARD_MIN}>
                {shown.map((finding) => (
                  <AdvisorCard
                    key={finding.id}
                    finding={finding}
                    examples={examples}
                    cursor={rowProps(finding.id)}
                  />
                ))}
              </ErpGrid>
            )}
          </PanelBoundary>
        )}
      </ErpStack>
    );
  } else if (advisors.error) {
    body = (
      <LoadFailed
        title="The checks could not run"
        error={advisors.error}
        onRetry={advisors.reload}
      />
    );
  } else {
    body = <LoadingBody />;
  }

  return (
    <ErpPage
      size="default"
      icon={ShieldCheckIcon}
      eyebrow="Dashboard"
      title="Advisors"
      description="Rule-based checks across stock, invoices, payroll, contracts and approvals: what needs a look today, most severe first."
      actions={
        advisors.checks.length > 0 && (
          <RefreshButton
            loading={advisors.loading}
            onClick={advisors.reload}
            updatedAt={advisors.updatedAt}
          />
        )
      }
    >
      {body}
    </ErpPage>
  );
}
