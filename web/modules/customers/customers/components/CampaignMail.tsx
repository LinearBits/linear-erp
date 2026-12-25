import type { ReactNode } from 'react';
import { chromeText, cn, Skeleton } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpSection } from '@erp/components/PageKit';
import { fetchMailPreview, mailKey } from '../lib/campaigns';
import { text } from '../lib/customer360';

/**
 * The email as a customer gets it. The server that sends it writes the page,
 * and it is shown in a frame that runs no script, sends no form and opens no
 * link, so nothing an author typed can act on this screen.
 */
export function CampaignMail({
  id,
  row,
  chip,
}: {
  readonly id: string;
  readonly row: ErpRecord;
  readonly chip: ReactNode;
}) {
  const draft = text(row['status']) === 'draft';
  const written = Boolean(text(row['subject']) || text(row['message']));
  const saved = text(row['updated_at']) || text(row['version']);
  const mail = useErpResource(written ? mailKey(id, saved) : null, (signal) =>
    fetchMailPreview(id, signal),
  );
  const counted = mail.data?.counted ?? row['track_engagement'] === true;
  return (
    <ErpSection title="The email" padded actions={chip}>
      <div className={cn(chromeText.sm, 'flex max-w-2xl flex-col gap-2 text-ink wrap-anywhere')}>
        <p className="m-0 font-semibold">
          {mail.data?.subject || text(row['subject']) || 'No subject yet'}
        </p>
        {mail.data ? (
          <iframe
            title="The email as a customer gets it"
            sandbox=""
            srcDoc={mail.data.html}
            className="h-[28rem] w-full rounded-[var(--radius)] border border-edge bg-white"
          />
        ) : written && mail.loading ? (
          <Skeleton ariaLabel="Loading the email" className="h-64" />
        ) : (
          <Plain row={row} />
        )}
        {written && (
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            {`“Customer name” stands for each customer’s own name. ${countingLine(draft, counted)}`}
          </p>
        )}
      </div>
    </ErpSection>
  );
}

function countingLine(draft: boolean, counted: boolean): string {
  if (!draft)
    return counted ? 'Opens and clicks are counted.' : 'Opens and clicks are not counted.';
  return counted
    ? 'Opens and clicks will be counted, but not for a test.'
    : 'Opens and clicks will not be counted. Edit the campaign to switch that on.';
}

/** The words as typed, for when the server could not show the email. */
function Plain({ row }: { readonly row: ErpRecord }) {
  const button = text(row['button_label']);
  return (
    <>
      <p className="m-0 whitespace-pre-line text-ink2">
        {text(row['message']) || 'No message yet'}
      </p>
      {button && (
        <p className="m-0 text-ink3">
          {`Button: ${button}, to ${text(row['button_url']) || 'no address yet'}`}
        </p>
      )}
    </>
  );
}
