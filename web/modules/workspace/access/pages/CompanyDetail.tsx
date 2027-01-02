import {
  ArrowRightLeftIcon,
  LandmarkIcon,
  PackageIcon,
  PencilLineIcon,
  ReceiptIcon,
  ShoppingBagIcon,
  UserRoundIcon,
  UsersIcon,
  WarehouseIcon,
} from 'lucide-react';
import { hueForCategory } from '@linearbits/sdk';
import { Btn, Chip, chromeText, cn, focusRing, RADIUS_SHELL } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, monthLabel } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpRole } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpStack } from '@erp/components/PageKit';
import { SmartButtonsBar, type SmartButtonItem } from '@erp/components/SmartButtonsBar';
import { isWorkspaceOwner } from '../lib/workspaceAdmin';
import { countMembers } from '../lib/workspace';
import { companyField as str, companyId, isActiveCompany } from '../lib/companies';
import { DetailList } from '../components/DetailList';
import { When } from '../components/When';

/** A company's profile, its member count, and a way to switch to it or edit it. */
export function CompanyDetail({
  company,
  current,
  isDefault,
  canSwitch,
  onSwitch,
}: {
  readonly company: ErpRecord;
  readonly current: boolean;
  readonly isDefault: boolean;
  readonly canSwitch: boolean;
  readonly onSwitch: () => void;
}) {
  const can = useErpCan();
  const callerRole = useErpRole();
  const id = companyId(company);
  // The user list is scoped to the open company, so only its members can be
  // counted; asking for another company's would be refused.
  const members = useErpResource(
    can('users:view') && current && id ? `access:company-members:${id}` : null,
    (signal) => countMembers(id, signal),
  );
  const fy = Number(company['fiscal_year_start']);
  const website = str(company, 'website');
  const created = str(company, 'created_at');
  const active = isActiveCompany(company);
  const quickLinks: SmartButtonItem[] = current
    ? [
        ...(can('product:view')
          ? [
              {
                key: 'catalog',
                icon: PackageIcon,
                label: 'Catalog',
                value: 'Products',
                to: erpModulePath('catalog'),
                hue: hueForCategory('Operations'),
              },
            ]
          : []),
        ...(can('users:view')
          ? [
              {
                key: 'people',
                icon: UsersIcon,
                label: 'Access',
                value: members.data !== undefined ? formatCount(members.data) : 'People',
                to: erpModulePath('access', 'people'),
                hue: hueForCategory('Workspace'),
              },
            ]
          : []),
        ...(can('employee:view')
          ? [
              {
                key: 'hr',
                icon: UserRoundIcon,
                label: 'HR Staff',
                value: 'Employees',
                to: erpModulePath('hr', 'employees'),
                hue: hueForCategory('People'),
              },
            ]
          : []),
        ...(can('sale:create')
          ? [
              {
                key: 'pos',
                icon: ShoppingBagIcon,
                label: 'POS Till',
                value: 'Sell',
                to: erpModulePath('pos', 'sell'),
                hue: hueForCategory('Sales'),
              },
            ]
          : []),
        ...(can('stocklevel:view')
          ? [
              {
                key: 'inventory',
                icon: WarehouseIcon,
                label: 'Inventory',
                value: 'Stock',
                to: erpModulePath('inventory'),
                hue: hueForCategory('Operations'),
              },
            ]
          : []),
        ...(can('sale:view')
          ? [
              {
                key: 'sales',
                icon: ReceiptIcon,
                label: 'Sales',
                value: 'Orders',
                to: erpModulePath('sales'),
                hue: hueForCategory('Sales'),
              },
            ]
          : []),
        ...(can('journalentry:view')
          ? [
              {
                key: 'finance',
                icon: LandmarkIcon,
                label: 'Finance',
                value: 'Ledger',
                to: erpModulePath('finance'),
                hue: hueForCategory('Finance'),
              },
            ]
          : []),
      ]
    : [];

  return (
    <ErpStack tight>
      <div className="flex flex-wrap gap-1.5">
        <Chip tone={active ? 'good' : 'muted'} icon={null}>
          {active ? 'Active' : 'Inactive'}
        </Chip>
        {current && (
          <Chip tone="accent" icon={null}>
            Open now
          </Chip>
        )}
        {isDefault && (
          <Chip tone="warn" icon={null}>
            Default company
          </Chip>
        )}
      </div>
      {quickLinks.length > 0 && (
        <SmartButtonsBar
          items={quickLinks}
          label="Jump to modules in this company"
          className="mb-0"
        />
      )}
      {can('users:view') && (
        <div
          className={cn(
            RADIUS_SHELL,
            'flex items-center gap-3 border border-[var(--eh-line)] bg-[var(--eh-soft)] px-[var(--erp-cell-x,0.75rem)] py-2',
          )}
        >
          <span className={cn(chromeText.xs, 'flex-1 text-ink2')}>Team members with access</span>
          {current ? (
            <span
              className={cn(chromeText.title, 'erp-num text-[var(--eh-ink)]')}
              aria-busy={members.loading}
            >
              {members.data !== undefined ? formatCount(members.data) : members.error ? '—' : '…'}
            </span>
          ) : (
            <span className={cn(chromeText.xs, 'text-ink3')}>
              Counted when this company is open
            </span>
          )}
        </div>
      )}
      <DetailList
        items={[
          { label: 'Legal name', value: str(company, 'legal_name') },
          { label: 'Code', value: str(company, 'code') },
          { label: 'Registration no.', value: str(company, 'registration_number') },
          { label: 'Tax ID', value: str(company, 'tax_id') },
          { label: 'Currency', value: str(company, 'currency') },
          { label: 'Time zone', value: str(company, 'timezone') },
          {
            label: 'Fiscal year starts',
            value:
              Number.isInteger(fy) && fy >= 1 && fy <= 12
                ? monthLabel(`2026-${String(fy).padStart(2, '0')}`, 'name')
                : '',
          },
          {
            label: 'Prices',
            value: company['prices_include_tax'] === true ? 'Include tax' : 'Before tax',
          },
          { label: 'Email', value: str(company, 'email') },
          { label: 'Phone', value: str(company, 'phone') },
          {
            label: 'Website',
            value: /^https?:\/\//i.test(website) ? (
              <a
                href={website}
                target="_blank"
                rel="noreferrer noopener"
                className={cn(focusRing, 'text-[var(--eh-ink)] hover:underline')}
              >
                {website.replace(/^https?:\/\//i, '')}
              </a>
            ) : (
              website
            ),
          },
          {
            label: 'Address',
            value: ['address', 'city', 'state', 'postal_code', 'country']
              .map((key) => str(company, key))
              .filter(Boolean)
              .join(', '),
          },
          { label: 'Created', value: created ? <When value={created} /> : '' },
        ]}
      />
      <div className="flex flex-wrap gap-2">
        {canSwitch && !current && (
          <Btn
            variant="primary"
            icon={<ArrowRightLeftIcon className="size-3.5" />}
            onClick={onSwitch}
          >
            Switch to this company
          </Btn>
        )}
        {can('companies:update') && id && (current || isWorkspaceOwner(callerRole)) && (
          <ButtonLink
            to={`${erpModulePath('settings', 'companies')}?record=${encodeURIComponent(id)}`}
            icon={<PencilLineIcon className="size-3.5" />}
          >
            Edit profile
          </ButtonLink>
        )}
      </div>
    </ErpStack>
  );
}
