import { useState } from 'react';
import { Building2Icon } from 'lucide-react';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import { chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import {
  useErpBootstrap,
  useErpCan,
  useErpCompany,
  useErpCurrency,
  useErpSession,
} from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import {
  SISTER_COMPANIES_KEY,
  type SisterCompany,
  type SisterDocuments,
} from '../lib/betweenCompanies';
import { financePath } from '../lib/links';
import { companyDay } from '../lib/periods';
import { PanelSkeleton } from '../components/ReportParts';
import { SisterCompanyCard } from '../components/SisterCompanies';
import { SisterDocumentsTable } from '../components/SisterDocumentsTable';
import { SisterPaymentSheet } from '../components/SisterPaymentSheet';
import { SisterPaymentsList } from '../components/SisterPayments';

/**
 * Finance → Between companies: which customer and supplier each other company
 * of the workspace is, the invoices between them whose two sides differ, and
 * what one paid for the other.
 */
export default function BetweenCompaniesPage() {
  const can = useErpCan();
  const session = useErpSession();
  const enabled = useErpBootstrap().data?.enabledModules;
  const currency = useErpCurrency() ?? '';
  const today = companyDay(useErpCompany()?.timezone);
  const [paying, setPaying] = useState<SisterCompany | null>(null);
  const seesCompanies = can('account:view');
  const seesDocuments = can('invoice:view');
  const companies = useReviewResource<{ readonly companies: readonly SisterCompany[] }>(
    seesCompanies ? SISTER_COMPANIES_KEY : null,
    (signal) => callErpFunction('getSisterCompanies', {}, signal),
  );
  const list = companies.data?.companies;
  const companiesReady = !companies.loading && !companies.lastError && !companies.error;
  const payingCompany =
    paying?.company_id && seesCompanies && can('journalentry:create')
      ? list?.find(
          (company) => company.known && company.can_pay && company.company_id === paying.company_id,
        )
      : undefined;
  const marked = !list || list.some((c) => c.customer_id || c.supplier_id);
  const documents = useReviewResource<SisterDocuments>(
    seesDocuments && marked ? 'fn:getSisterDocuments:all' : null,
    (signal) => callErpFunction('getSisterDocuments', {}, signal),
  );
  const tenantId = session.status === 'ready' ? session.selection.tenantId : '';
  const picks = {
    customer: areBackendCodesEnabled(['customers'], enabled) && can('customer:view'),
    supplier: areBackendCodesEnabled(['vendors'], enabled) && can('vendor:view'),
  };

  return (
    <ErpPage
      icon={Building2Icon}
      eyebrow="Finance"
      title="Between companies"
      description="What the companies of your workspace sell, owe and pay for each other, booked on both sides."
      actions={
        <ButtonLink size="sm" variant="quiet" to={financePath('companies-together')}>
          Companies together
        </ButtonLink>
      }
    >
      <ErpStack>
        {seesCompanies && (
          <ErpSection
            title="Your other companies"
            description="Say which customer and which supplier each one is here."
            count={list?.length}
            landmark
          >
            {companies.lastError && list && (
              <LoadFailed
                title="Could not refresh your other companies"
                error={companies.lastError}
                onRetry={companies.reload}
              />
            )}
            {companies.error && !list ? (
              <LoadFailed
                title="Could not load your other companies"
                error={companies.error}
                onRetry={companies.reload}
              />
            ) : !list ? (
              <PanelSkeleton label="Loading your other companies" lines={4} />
            ) : list.length === 0 ? (
              <EmptyState
                className="py-8"
                icon={<Building2Icon />}
                title="No other company to show"
                hint="Add another company to this workspace, or ask an administrator for a role in one."
              />
            ) : (
              <ul className="m-0 list-none p-0">
                {list.map((company) => (
                  <SisterCompanyCard
                    key={`${company.company_id ?? ''}|${company.customer_id}|${company.supplier_id}`}
                    company={company}
                    canEdit={companiesReady && can('account:edit')}
                    picks={picks}
                    onPay={
                      companiesReady && can('journalentry:create') && company.company_id
                        ? () => setPaying(company)
                        : undefined
                    }
                  />
                ))}
              </ul>
            )}
          </ErpSection>
        )}
        {seesDocuments && marked && (
          <ErpSection
            title="Invoices that do not match"
            description="An invoice of one company and its bill in the other, where one is missing or says something else."
            count={documents.data?.rows.length}
            landmark
          >
            {documents.lastError && documents.data && (
              <LoadFailed
                title="Could not refresh the invoices"
                error={documents.lastError}
                onRetry={documents.reload}
              />
            )}
            {documents.error && !documents.data ? (
              <LoadFailed
                title="Could not compare the invoices"
                error={documents.error}
                onRetry={documents.reload}
              />
            ) : !documents.data ? (
              <PanelSkeleton label="Comparing the invoices" lines={3} />
            ) : (
              <>
                {documents.data.rows.length === 0 ? (
                  <p className={cn(chromeText.sm, 'm-0 px-3 py-4 text-ink3')}>
                    {documents.data.more || documents.data.unreadable > 0
                      ? 'No differences found in the invoices compared.'
                      : 'Every invoice between your companies says the same on both sides.'}
                  </p>
                ) : (
                  <SisterDocumentsTable
                    rows={documents.data.rows}
                    tenantId={tenantId}
                    canDraft={can('invoice:create')}
                    ready={!documents.loading && !documents.lastError && !documents.error}
                  />
                )}
                {(documents.data.more || documents.data.unreadable > 0) && (
                  <p className={cn(chromeText.xs, 'm-0 border-t border-edge px-3 py-2 text-ink3')}>
                    {[
                      documents.data.more && 'There are more than this list holds.',
                      documents.data.unreadable > 0 &&
                        'Invoices with companies you have no role in are left out.',
                    ]
                      .filter(Boolean)
                      .join(' ')}
                  </p>
                )}
              </>
            )}
          </ErpSection>
        )}
        <ErpSection
          title="Paid for each other"
          description="Bills, expenses and money one company paid for another, and what was paid back."
          landmark
        >
          <SisterPaymentsList />
        </ErpSection>
      </ErpStack>
      {payingCompany && (
        <SisterPaymentSheet
          key={payingCompany.company_id}
          company={payingCompany}
          companyReady={companiesReady}
          currency={currency}
          today={today}
          onClose={() => setPaying(null)}
        />
      )}
    </ErpPage>
  );
}
