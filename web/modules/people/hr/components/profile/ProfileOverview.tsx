import { useState, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { Btn, chromeText, cn, focusRing, Meter, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { humanize, type ErpRecord } from '@erp/kit/entity';
import { isoDayOf } from '@erp/kit/days';
import { countOf, formatCount, formatMoney, formatPercent } from '@erp/kit/format';
import { CustomFieldsSection } from '@erp/components/CustomFields';
import { RecordPanels } from '@erp/components/RecordExtensions';
import { ErpGrid, ErpSection, ErpStack, SplitView } from '@erp/components/PageKit';
import { LoadFailed, Monogram, SeeAll } from '@erp/components/CommerceBlocks';
import { profileLink } from '../../lib/links';
import {
  summarizeChecklist,
  type ChecklistItem,
  type DepartmentRow,
  type Person,
} from '../../lib/people';
import { num, text } from '../../lib/raw';
import { EMPLOYMENT_TYPE, optionOf } from '../../lib/statuses';
import { dayText } from '../format';
import { BenefitsPanel } from './BenefitsPanel';
import { ChangesSection } from './ChangesSection';
import { EmployeeRolesPanel } from './EmployeeRolesPanel';

const REPORTS_SHOWN = 8;

interface DetailItem {
  readonly label: string;
  readonly value: ReactNode;
}

/** Label and value pairs; blank values show a dash, or drop out when `showEmpty` is off. */
function DetailList({
  items,
  showEmpty,
}: {
  readonly items: readonly DetailItem[];
  readonly showEmpty: boolean;
}) {
  const shown = showEmpty ? items : items.filter((item) => item.value !== '' && item.value != null);
  if (shown.length === 0)
    return <p className={cn(chromeText.sm, 'text-ink3')}>Nothing recorded yet.</p>;
  return (
    <ErpGrid as="dl" min="11rem">
      {shown.map(({ label, value }) => (
        <div key={label} className="flex min-w-0 flex-col gap-0.5">
          <dt className={cn(chromeText.xs, 'text-ink3')}>{label}</dt>
          <dd className={cn(chromeText.sm, 'm-0 min-w-0 break-words text-ink')}>{value || '—'}</dd>
        </div>
      ))}
    </ErpGrid>
  );
}

function PersonLink({
  id,
  name,
  detail,
}: {
  readonly id: string;
  readonly name: string;
  readonly detail?: string | undefined;
}) {
  return (
    <Link
      to={profileLink(id)}
      className={cn(
        focusRing,
        '-mx-1 flex min-w-0 items-center gap-2 rounded px-1 py-1 hover:bg-panel2',
      )}
    >
      <Monogram name={name} size="sm" />
      <span className="min-w-0">
        <span className={cn(chromeText.sm, 'block truncate text-ink')}>{name}</span>
        {detail && <span className={cn(chromeText.xs, 'block truncate text-ink3')}>{detail}</span>}
      </span>
    </Link>
  );
}

/** A titled block inside the side inspector. */
function SideBlock({
  title,
  actions,
  children,
}: {
  readonly title: string;
  readonly actions?: ReactNode;
  readonly children: ReactNode;
}) {
  return (
    <ErpSection
      title={title}
      actions={actions}
      level={3}
      flush
      landmark
      padded
      collapsible={false}
      bodyClassName="flex flex-col gap-2"
    >
      {children}
    </ErpSection>
  );
}

/**
 * The profile's Overview tab: job and contact details (and benefits) in the
 * main column, the reporting line, onboarding and notes in a side inspector
 * the viewer can hide.
 */
export function ProfileOverview({
  id,
  record,
  department,
  people,
  staffIncomplete,
  checklist,
  checklistError,
  retryChecklist,
  currency,
  showBenefits,
  showEmpty,
}: {
  readonly id: string;
  readonly record: ErpRecord;
  readonly department: DepartmentRow | undefined;
  readonly people: readonly Person[];
  readonly staffIncomplete: boolean;
  readonly checklist: readonly ChecklistItem[] | undefined;
  readonly checklistError: string | null | undefined;
  readonly retryChecklist: () => void;
  readonly currency: string | undefined;
  readonly showBenefits: boolean;
  /** Lists blank fields with a dash instead of leaving them out. */
  readonly showEmpty: boolean;
}) {
  const [showReports, setShowReports] = useState(false);
  const managerId = text(record['manager_id']);
  const managerName = people.find((p) => p.id === managerId)?.name ?? 'Manager';
  const reports = people.filter((p) => p.managerId === id && p.id !== id);
  const onboarding = summarizeChecklist(checklist ?? []);
  const type = text(record['employment_type']);
  const notes = text(record['notes']);

  const job: DetailItem[] = [
    { label: 'Job title', value: text(record['job_title']) },
    {
      label: 'Department',
      value: department ? (
        <Link
          to={`${erpModulePath('hr', 'teams')}?q=${encodeURIComponent(department.name)}`}
          className={cn(focusRing, 'rounded text-[var(--eh-ink)] hover:underline')}
        >
          {department.name}
        </Link>
      ) : (
        ''
      ),
    },
    { label: 'Employee code', value: text(record['employee_number']) },
    { label: 'Employment', value: type ? optionOf(EMPLOYMENT_TYPE, type).label : '' },
    {
      label: 'Probation ends',
      value: isoDayOf(record['probation_end_date']) ? dayText(record['probation_end_date']) : '',
    },
    { label: 'Work location', value: text(record['work_location']) },
    {
      label: 'Pay basis',
      value: text(record['salary_type']) ? humanize(text(record['salary_type'])) : '',
    },
    {
      label: 'Pay',
      value:
        record['salary_type'] === 'hourly'
          ? record['hourly_rate'] != null
            ? `${formatMoney(num(record['hourly_rate']), currency)} an hour`
            : ''
          : record['salary'] != null
            ? formatMoney(num(record['salary']), currency)
            : '',
    },
    { label: 'Overtime', value: record['overtime_pay'] === 'none' ? 'Not paid' : '' },
    { label: 'Tax number', value: text(record['tax_id']) },
    { label: 'Social insurance number', value: text(record['social_security_number']) },
    { label: 'Schedule', value: text(record['work_schedule']) },
  ];
  const contact: DetailItem[] = [
    { label: 'Work email', value: text(record['email']) },
    { label: 'Phone', value: text(record['phone']) || text(record['mobile']) },
    { label: 'Personal email', value: text(record['personal_email']) },
    { label: 'Nationality', value: text(record['nationality']) },
    {
      label: 'Emergency contact',
      value: [
        text(record['emergency_contact_name']),
        text(record['emergency_contact_relationship']),
      ]
        .filter(Boolean)
        .join(' · '),
    },
    { label: 'Emergency phone', value: text(record['emergency_contact_phone']) },
    {
      label: 'City',
      value: [text(record['city']), text(record['country'])].filter(Boolean).join(', '),
    },
  ];

  const side = (
    <div>
      <SideBlock title="Reporting line">
        <div>
          <p className={cn(chromeText.xs, 'mb-1 text-ink3')}>Reports to</p>
          {managerId === id ? (
            <p className={cn(chromeText.sm, 'text-warn')}>Invalid manager assignment</p>
          ) : managerId ? (
            <PersonLink id={managerId} name={managerName} />
          ) : (
            <p className={cn(chromeText.sm, 'text-ink3')}>Nobody (top of the chart)</p>
          )}
        </div>
        <div>
          <p className={cn(chromeText.xs, 'mb-1 text-ink3')}>
            {`Direct reports · ${staffIncomplete ? '≥' : ''}${formatCount(reports.length)}`}
          </p>
          {reports.length === 0 ? (
            <p className={cn(chromeText.sm, 'text-ink3')}>
              {staffIncomplete ? 'Staff list incomplete' : 'None'}
            </p>
          ) : (
            <ul className="flex flex-col">
              {(showReports ? reports : reports.slice(0, REPORTS_SHOWN)).map((p) => (
                <li key={p.id}>
                  <PersonLink id={p.id} name={p.name} {...(p.title ? { detail: p.title } : {})} />
                </li>
              ))}
              {reports.length > REPORTS_SHOWN && (
                <li className={cn(chromeText.xs, 'pt-1 text-ink3')}>
                  <Btn
                    size="xs"
                    variant="quiet"
                    aria-expanded={showReports}
                    onClick={() => setShowReports(!showReports)}
                  >
                    {showReports
                      ? 'Show fewer reports'
                      : `Show ${countOf(reports.length - REPORTS_SHOWN, 'more report', 'more reports')}`}
                  </Btn>
                </li>
              )}
            </ul>
          )}
        </div>
      </SideBlock>
      <SideBlock
        title="Onboarding"
        actions={
          <SeeAll to={`${erpModulePath('hr', 'onboarding')}?employee=${encodeURIComponent(id)}`}>
            Checklist
          </SeeAll>
        }
      >
        {checklistError && (
          <LoadFailed quiet what="the checklist" error={checklistError} onRetry={retryChecklist} />
        )}
        {!checklist ? (
          checklistError ? null : (
            <Skeleton className="h-8 w-full" />
          )
        ) : onboarding.total === 0 ? (
          <p className={cn(chromeText.sm, 'text-ink3')}>No onboarding checklist.</p>
        ) : (
          <>
            <Meter
              value={onboarding.percent}
              max={100}
              height={6}
              tone={onboarding.done === onboarding.total ? 'good' : 'accent'}
              label={`${formatPercent(onboarding.percent, 0)} of onboarding done`}
            />
            <span className={cn(chromeText.xs, 'text-ink2 tabular-nums')}>
              {`${formatCount(onboarding.done)} of ${countOf(onboarding.total, 'step')} done`}
            </span>
          </>
        )}
      </SideBlock>
      {notes && (
        <SideBlock title="Notes">
          <p className={cn(chromeText.sm, 'whitespace-pre-line text-ink2')}>{notes}</p>
        </SideBlock>
      )}
    </div>
  );

  return (
    <SplitView inspectorTitle="Team & onboarding" inspector={side} prefKey="profileSide">
      <ErpStack>
        <ErpSection title="Job" description="Role, department, schedule, and pay." padded>
          <DetailList items={job} showEmpty={showEmpty} />
        </ErpSection>
        <ChangesSection
          record={record}
          name={text(record['full_name']) || 'Employee'}
          currency={currency}
          canChange={!['terminated', 'resigned'].includes(text(record['employment_status']))}
        />
        <ErpSection
          title="Contact"
          description="How to reach them, and who to call in an emergency."
          padded
        >
          <DetailList items={contact} showEmpty={showEmpty} />
        </ErpSection>
        <CustomFieldsSection entity="Employee" record={record} permission="employees:edit" />
        <RecordPanels entity="Employee" record={record} />
        <EmployeeRolesPanel
          userId={text(record['user_id'])}
          name={text(record['first_name']) || text(record['full_name']) || 'this person'}
        />
        {showBenefits && <BenefitsPanel employeeId={id} currency={currency} />}
      </ErpStack>
    </SplitView>
  );
}
