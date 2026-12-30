import { useMemo, useState } from 'react';
import {
  ClipboardCheckIcon,
  ShieldAlertIcon,
  UserCogIcon,
  UserRoundXIcon,
  UsersIcon,
} from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { formatCount, showingOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useErpCan } from '@erp/hooks/useErpSession';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { DataTable } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import {
  EXPIRING_DAYS,
  endsSoon,
  filterPeople,
  isQuiet,
  QUIET_DAYS,
  REVIEW_CSV_HEADER,
  REVIEW_FILTERS,
  REVIEW_SORTS,
  reviewCsvRows,
  sortPeople,
  type AccessReview,
  type ReviewFilter,
  type ReviewSort,
} from '../lib/duties';
import { accessReviewColumns } from '../components/accessReviewColumns';
import { PermissionPairs } from '../components/PermissionPairs';
import { SignedReviews, SignOffSheet } from '../components/SignOffReview';

const VIEWS = ['people', 'pairs', 'signed'] as const;
type View = (typeof VIEWS)[number];

const FILTER_LABELS: Readonly<Record<ReviewFilter, string>> = {
  all: 'Everyone',
  pairs: 'Hold both',
  admins: 'Administrators',
  quiet: `Not in for ${QUIET_DAYS} days`,
  blocked: 'Cannot sign in',
  expiring: `Roles ending in ${EXPIRING_DAYS} days`,
};

/**
 * `/erp/access/review`: who has access to this company, with which roles and
 * branches and when they last signed in; who holds two permissions the company
 * keeps apart; the list of those; and the reviews that were signed off.
 */
export default function AccessReviewPage() {
  const [view, setView] = useQueryParam<View>('view', 'people', { allowed: VIEWS });
  const [filter, setFilter] = useQueryParam<ReviewFilter>('show', 'all', {
    allowed: REVIEW_FILTERS,
  });
  const [query, setQuery] = useQueryText('q');
  const [sort, setSort] = useQueryParam<ReviewSort | ''>('sort', '', { allowed: REVIEW_SORTS });
  const canOpenPerson = useErpCan()('users:view');
  const [signing, setSigning] = useState(false);
  const review = useErpResource('access:duties:review', (signal) =>
    callErpFunction<AccessReview | null>('getAccessReview', undefined, signal),
  );
  const people = useMemo(() => review.data?.people ?? [], [review.data]);
  const now = useMemo(() => new Date(), [people]);
  const counts: Readonly<Record<ReviewFilter, number>> = {
    all: people.length,
    pairs: people.filter((p) => p.pairs.length > 0).length,
    admins: people.filter((p) => p.administrator).length,
    quiet: people.filter((p) => isQuiet(p, now)).length,
    blocked: people.filter((p) => !p.can_sign_in).length,
    expiring: people.filter((p) => p.roles.some((role) => endsSoon(role, now))).length,
  };
  const shown = useMemo(
    () => sortPeople(filterPeople(people, filter, query, now), sort),
    [people, filter, query, now, sort],
  );
  const exportPeople = view === 'people' ? shown : people;
  const filtered = view === 'people' && (filter !== 'all' || query.trim() !== '');

  return (
    <ErpPage
      size="large"
      icon={ClipboardCheckIcon}
      eyebrow="People and access"
      title="Access review"
      description="Who can open this company, what they hold together, and when that was last checked."
      actions={
        <>
          <ReportCsvButton
            title={filtered ? 'Filtered access review' : 'Access review'}
            label={filtered ? 'Filtered CSV' : 'CSV'}
            accessibleLabel={filtered ? 'Download filtered access review as CSV' : undefined}
            header={REVIEW_CSV_HEADER}
            rows={() => reviewCsvRows(exportPeople)}
            disabled={exportPeople.length === 0}
          />
          <RefreshButton
            loading={review.loading}
            onClick={review.reload}
            updatedAt={review.updatedAt}
          />
          {review.data?.can_sign_off && (
            <Btn
              variant="primary"
              icon={<ClipboardCheckIcon className="size-3.5" />}
              onClick={() => setSigning(true)}
            >
              Sign off
            </Btn>
          )}
        </>
      }
    >
      <ErpStack>
        {review.data ? (
          <KpiRow label="Access at a glance" className="xl:grid-cols-4" busy={review.loading}>
            <StatTile label="People with access" value={formatCount(counts.all)} icon={UsersIcon} />
            <StatTile
              label="Hold two things kept apart"
              value={formatCount(counts.pairs)}
              icon={ShieldAlertIcon}
              tone={counts.pairs > 0 ? 'warn' : 'neutral'}
            />
            <StatTile
              label="Administrators"
              value={formatCount(counts.admins)}
              icon={UserCogIcon}
            />
            <StatTile
              label={`Not signed in for ${QUIET_DAYS} days`}
              value={formatCount(counts.quiet)}
              icon={UserRoundXIcon}
              tone={counts.quiet > 0 ? 'warn' : 'neutral'}
            />
          </KpiRow>
        ) : (
          !review.error && <KpiStripSkeleton count={4} />
        )}
        <Segments
          label="Show"
          value={view}
          onChange={(value) => setView(value, { push: true })}
          options={[
            { value: 'people', label: 'People' },
            { value: 'pairs', label: 'Kept apart' },
            { value: 'signed', label: 'Signed off', count: review.data?.signed.length },
          ]}
        />
        {review.error && view !== 'pairs' && (
          <LoadFailed
            title="The access review could not load"
            error={review.error}
            onRetry={review.reload}
          />
        )}
        {view === 'pairs' && <PermissionPairs />}
        {view === 'signed' && review.data && <SignedReviews reviews={review.data.signed} />}
        {view === 'people' && (review.data || !review.error) && (
          <ErpStack tight>
            <ErpToolbar
              label="Filter people"
              sticky
              start={
                <>
                  <Segments
                    label="People"
                    value={filter}
                    onChange={(value) => setFilter(value, { push: true })}
                    options={REVIEW_FILTERS.map((value) => ({
                      value,
                      label: FILTER_LABELS[value],
                      count: review.data ? counts[value] : undefined,
                    }))}
                  />
                  <SearchField
                    value={query}
                    onChange={setQuery}
                    label="Search by person, role or branch"
                    placeholder="Search people, roles or branches"
                    className="max-w-xs min-w-[12rem] flex-1"
                    slashFocus
                  />
                </>
              }
              end={
                <span className={cn(chromeText.xs, 'erp-num text-ink3')} aria-live="polite">
                  {review.data ? showingOf(shown.length, people.length, 'person', 'people') : ''}
                </span>
              }
            />
            <div className="erp-stacked-records">
              <DataTable
                label="Who has access"
                columns={accessReviewColumns(now, canOpenPerson)}
                sort={sort || undefined}
                onSort={(next) => setSort((next ?? '') as ReviewSort | '')}
                rows={shown}
                rowKey={(p) => p.user_id}
                loading={review.loading}
                failed={Boolean(review.error)}
                empty={
                  query || filter !== 'all'
                    ? noMatchesEmpty({
                        query,
                        onClear: () => {
                          setQuery('');
                          setFilter(null);
                        },
                        title: query ? 'Nobody matches that search' : 'Nobody here',
                      })
                    : { icon: <UsersIcon />, title: 'Nobody has access yet' }
                }
              />
            </div>
          </ErpStack>
        )}
      </ErpStack>
      {signing && review.data && (
        <SignOffSheet review={review.data} onClose={() => setSigning(false)} />
      )}
    </ErpPage>
  );
}
