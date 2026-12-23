import { LandmarkIcon, MapPinIcon } from 'lucide-react';
import { chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { str } from '@erp/kit/supplyStock';
import { ErpSection } from '@erp/components/PageKit';
import { optionOf, VENDOR_TAX_TREATMENTS } from '../lib/options';

function Details({ rows }: { readonly rows: readonly (readonly [string, string])[] }) {
  return (
    <dl className={cn(chromeText.sm, 'm-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1')}>
      {rows.map(([label, value]) => (
        <div key={label} className="contents">
          <dt className="text-ink3">{label}</dt>
          <dd className="m-0 min-w-0 break-words text-ink">{value}</dd>
        </div>
      ))}
    </dl>
  );
}

/** What orders and bills print about the supplier: tax numbers, address, tax treatment. */
export function SupplierTaxDetails({ vendor }: { readonly vendor: ErpRecord }) {
  const treatment = str(vendor['tax_treatment']) || 'standard';
  const rows = (
    [
      ['Tax number', str(vendor['tax_id'])],
      ['Registration number', str(vendor['registration_number'])],
      [
        'Address',
        [vendor['address'], vendor['city'], vendor['country']].map(str).filter(Boolean).join(', '),
      ],
    ] as const
  ).filter(([, value]) => value);
  return (
    <ErpSection title="Tax and address" icon={MapPinIcon} level={3} flush padded>
      {rows.length === 0 && treatment === 'standard' ? (
        <EmptyState
          icon={<MapPinIcon />}
          title="No tax number or address"
          hint="Add them to the supplier so orders and bills carry them."
        />
      ) : (
        <Details
          rows={[...rows, ['Tax', optionOf(VENDOR_TAX_TREATMENTS, treatment)?.label ?? treatment]]}
        />
      )}
    </ErpSection>
  );
}

/** The account a payment goes to; rendered only for people who may see it. */
export function SupplierBankDetails({ vendor }: { readonly vendor: ErpRecord }) {
  const rows = (
    [
      ['Bank', str(vendor['bank_name'])],
      ['Account number', str(vendor['bank_account_number'])],
      ['IBAN', str(vendor['iban']).replace(/(.{4})(?=.)/g, '$1 ')],
      ['SWIFT', str(vendor['swift'])],
    ] as const
  ).filter(([, value]) => value);
  return (
    <ErpSection title="Bank details" icon={LandmarkIcon} level={3} flush padded>
      {rows.length === 0 ? (
        <EmptyState
          icon={<LandmarkIcon />}
          title="No bank details"
          hint="Add the account you pay this supplier to."
        />
      ) : (
        <Details rows={rows} />
      )}
    </ErpSection>
  );
}
