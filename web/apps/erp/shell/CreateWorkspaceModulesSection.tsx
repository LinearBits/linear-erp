import { useState } from 'react';
import { CheckIcon, PlusIcon, Trash2Icon, UsersIcon } from 'lucide-react';
import { Btn, Field, INPUT_CLS, SheetSection, TextInput, chromeText, cn } from '@linearbits/sdk/ui';
import { sendJson } from '@erp-platform/api/http';

export interface StarterOptionalModule {
  readonly id: string;
  readonly label: string;
  readonly hint: string;
}

export const STARTER_OPTIONAL_MODULES: readonly StarterOptionalModule[] = [
  { id: 'promotions', label: 'Promotions', hint: 'Discounts, bundles & campaign pricing' },
  { id: 'loyalty', label: 'Loyalty', hint: 'Customer points, tiers & rewards' },
  { id: 'giftcards', label: 'Gift cards', hint: 'Store credit & issued gift cards' },
  { id: 'tips', label: 'Shift tips', hint: 'Tip pools & register payouts' },
  { id: 'bookings', label: 'Bookings', hint: 'Appointments & service schedules' },
  { id: 'reservations', label: 'Reservations', hint: 'Tables & dining seating' },
  { id: 'b2b', label: 'B2B trade', hint: 'Trade tiers, quotes & contracts' },
  { id: 'commissions', label: 'Commissions', hint: 'Sales team commission rules' },
  { id: 'rma', label: 'Returns & RMA', hint: 'Online return authorizations' },
  { id: 'subscriptions', label: 'Subscriptions', hint: 'Recurring customer billing' },
  { id: 'memberships', label: 'Memberships', hint: 'Member tiers, enrollment & renewals' },
  { id: 'events', label: 'Events', hint: 'Event planning & session schedules' },
  { id: 'ticketing', label: 'Event ticketing', hint: 'Ticket types, issuance & cancellations' },
  { id: 'support', label: 'Customer support', hint: 'Customer cases & help articles' },
  { id: 'tickets', label: 'Helpdesk tickets', hint: 'Ticket assignments, replies & notes' },
  { id: 'knowledge', label: 'Knowledge base', hint: 'Articles, reviews & reading lists' },
  { id: 'collaboration', label: 'Collaboration', hint: 'Shared tasks, comments & mentions' },
  { id: 'forecasting', label: 'Demand forecasting', hint: 'Demand forecasts & replenishment' },
  { id: 'assets', label: 'Fixed assets', hint: 'Asset register & depreciation schedules' },
  { id: 'budgeting', label: 'Budget planning', hint: 'Account budgets & actual spending' },
  { id: 'payroll', label: 'Payroll', hint: 'Pay runs, adjustments & payslips' },
  { id: 'benefits', label: 'Employee benefits', hint: 'Benefit plans & enrollment' },
  { id: 'performance', label: 'Performance reviews', hint: 'Employee goals & reviews' },
  { id: 'timesheets', label: 'Timesheets', hint: 'Billable & staff hours tracking' },
  { id: 'scheduling', label: 'Scheduling', hint: 'Staff shift schedules & rosters' },
  { id: 'recruitment', label: 'Recruitment', hint: 'Job postings & hiring pipeline' },
  { id: 'training', label: 'Training', hint: 'Employee courses & certifications' },
];

export interface InitialTeamInvite {
  readonly email: string;
  readonly role: string;
}

const INVITE_ROLE_OPTIONS = [
  { value: 'company_admin', label: 'Company Admin' },
  { value: 'manager', label: 'Manager' },
  { value: 'accountant', label: 'Accountant' },
  { value: 'supervisor', label: 'Supervisor' },
  { value: 'cashier', label: 'Cashier' },
  { value: 'employee', label: 'Employee' },
] as const;

export async function sendInitialWorkspaceInvites(
  tenantId: string,
  companyId: string,
  invites: readonly InitialTeamInvite[],
): Promise<{ readonly sent: number; readonly failed: number }> {
  const valid = invites
    .map((invite) => ({
      email: invite.email.trim().toLowerCase(),
      role: invite.role,
    }))
    .filter((invite) => invite.email && invite.email.includes('@'));
  if (valid.length === 0) return { sent: 0, failed: 0 };
  const results = await Promise.allSettled(
    valid.map((invite) =>
      sendJson(`/api/v1/companies/${encodeURIComponent(companyId)}/invitations`, {
        method: 'POST',
        headers: {
          'X-Tenant-ID': tenantId,
          'X-Company-ID': companyId,
        },
        body: { email: invite.email, role: invite.role },
      }),
    ),
  );
  let sent = 0;
  let failed = 0;
  for (const res of results) {
    if (res.status === 'fulfilled') sent += 1;
    else failed += 1;
  }
  return { sent, failed };
}

export function CreateWorkspaceModulesSection({
  selectedModules,
  onToggleModule,
  invites,
  onChangeInvites,
}: {
  readonly selectedModules: readonly string[];
  readonly onToggleModule: (moduleId: string) => void;
  readonly invites: readonly InitialTeamInvite[];
  readonly onChangeInvites: (next: readonly InitialTeamInvite[]) => void;
}) {
  const [inviteEmail, setInviteEmail] = useState('');
  const [inviteRole, setInviteRole] = useState('manager');
  const [inviteError, setInviteError] = useState<string | null>(null);
  const selectedSet = new Set(selectedModules);

  const addInvite = () => {
    const email = inviteEmail.trim().toLowerCase();
    if (!email || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
      setInviteError('Enter a valid teammate email address.');
      return;
    }
    if (invites.some((item) => item.email.toLowerCase() === email)) {
      setInviteError('That email is already queued.');
      return;
    }
    setInviteError(null);
    onChangeInvites([...invites, { email, role: inviteRole }]);
    setInviteEmail('');
  };

  return (
    <>
      <SheetSection
        title="Starter modules"
        description="All modules start enabled. Deselect any optional apps you want to turn off for this workspace."
      >
        <div
          role="group"
          aria-label="Optional starter modules"
          className="grid grid-cols-1 gap-2 sm:grid-cols-2"
        >
          {STARTER_OPTIONAL_MODULES.map((mod) => {
            const active = selectedSet.has(mod.id);
            return (
              <button
                tabIndex={0}
                key={mod.id}
                type="button"
                aria-pressed={active}
                onClick={() => onToggleModule(mod.id)}
                className={cn(
                  'flex items-start gap-2.5 rounded-[var(--radius)] border px-3 py-2 text-start transition-colors',
                  active
                    ? 'border-border-brand bg-accent/10 text-foreground'
                    : 'border-border-control bg-field text-ink2 hover:border-border-control-hover hover:text-foreground',
                )}
              >
                <span
                  aria-hidden="true"
                  className={cn(
                    'mt-0.5 grid size-4 shrink-0 place-items-center rounded border',
                    active
                      ? 'border-accent bg-accent text-accent-contrast'
                      : 'border-border-control bg-surface-100',
                  )}
                >
                  {active && <CheckIcon className="size-2.5" strokeWidth={3} />}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block text-[12.5px] leading-tight font-medium text-foreground">
                    {mod.label}
                  </span>
                  <span className={cn(chromeText.xs, 'block text-ink3')}>{mod.hint}</span>
                </span>
              </button>
            );
          })}
        </div>
      </SheetSection>

      <SheetSection
        title="Invite initial teammates"
        description="Optional. Send role-scoped invitations as soon as your workspace is ready."
      >
        <div className="flex flex-col gap-2.5">
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-[minmax(0,1fr)_10rem_auto]">
            <Field label="Teammate email" labelOptional={<span>Optional</span>}>
              <TextInput
                type="email"
                value={inviteEmail}
                onChange={(e) => {
                  setInviteEmail(e.target.value);
                  setInviteError(null);
                }}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') {
                    e.preventDefault();
                    addInvite();
                  }
                }}
                placeholder="alex@company.com"
                className="border-border-control bg-field hover:border-border-control-hover"
              />
            </Field>
            <Field label="Role">
              <select
                aria-label="Teammate role"
                className={cn(INPUT_CLS, 'h-9 border-border-control bg-field text-[12.5px]')}
                value={inviteRole}
                onChange={(e) => setInviteRole(e.target.value)}
              >
                {INVITE_ROLE_OPTIONS.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </Field>
            <div className="flex items-end">
              <Btn
                type="button"
                variant="quiet"
                size="sm"
                icon={<PlusIcon className="size-3.5" />}
                onClick={addInvite}
              >
                Add
              </Btn>
            </div>
          </div>
          {inviteError && (
            <p role="alert" className={cn(chromeText.xs, 'm-0 font-medium text-bad')}>
              {inviteError}
            </p>
          )}
          {invites.length > 0 && (
            <ul
              aria-label="Queued workspace invitations"
              className="m-0 flex list-none flex-col gap-1.5 p-0"
            >
              {invites.map((item) => (
                <li
                  key={item.email}
                  className="flex items-center justify-between gap-2 rounded-[var(--radius)] border border-border-muted bg-surface-75 px-3 py-1.5 text-[12px]"
                >
                  <span className="flex min-w-0 items-center gap-2 text-foreground">
                    <UsersIcon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
                    <span className="truncate font-mono">{item.email}</span>
                    <span className="rounded bg-surface-200 px-1.5 py-0.5 text-[12px] text-ink2">
                      {INVITE_ROLE_OPTIONS.find((r) => r.value === item.role)?.label ?? item.role}
                    </span>
                  </span>
                  <button
                    tabIndex={0}
                    type="button"
                    aria-label={`Remove ${item.email}`}
                    onClick={() =>
                      onChangeInvites(invites.filter((entry) => entry.email !== item.email))
                    }
                    className="grid size-6 shrink-0 place-items-center rounded text-ink3 hover:bg-surface-200 hover:text-bad"
                  >
                    <Trash2Icon className="size-3.5" />
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      </SheetSection>
    </>
  );
}
