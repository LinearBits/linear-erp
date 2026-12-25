import { LinkIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpSection } from '@erp/components/PageKit';
import { formatCount, formatPercent } from '@erp/kit/format';
import { shareOf, type CampaignLink } from '../lib/campaigns';

/** Each web address of the email, with how many people followed it. */
export function CampaignLinks({
  links,
  sent,
}: {
  readonly links: readonly CampaignLink[];
  readonly sent: number;
}) {
  const columns: readonly DataTableColumn<CampaignLink>[] = [
    {
      key: 'link',
      header: 'Link',
      wrap: true,
      render: (l) => (
        <span className="flex flex-col">
          {l.label && <span className="font-medium text-ink">{l.label}</span>}
          <span
            className={cn(
              l.label ? chromeText.xs : '',
              l.label ? 'text-ink3' : 'text-ink',
              'break-all',
            )}
          >
            {l.url}
          </span>
        </span>
      ),
    },
    {
      key: 'people',
      header: 'People',
      align: 'right',
      render: (l) => (
        <span className="flex flex-col items-end">
          <span className="tabular-nums text-ink">{formatCount(l.people)}</span>
          {sent > 0 && (
            <span className={cn(chromeText.xs, 'text-ink3')}>
              {`${formatPercent(shareOf(l.people, sent), 0)} of those sent`}
            </span>
          )}
        </span>
      ),
    },
    {
      key: 'clicks',
      header: 'Clicks',
      align: 'right',
      render: (l) => <span className="tabular-nums">{formatCount(l.clicks)}</span>,
    },
  ];
  return (
    <ErpSection
      title="Links"
      icon={LinkIcon}
      count={links.length}
      bodyClassName="p-2"
      keepDescription
      description="Each person counts once, each click every time. Opens are a rough count: some mail apps block the picture that counts them, and some load it before anyone looks. Programs that check mail for safety can also follow a link."
    >
      <DataTable
        label="Links of the email"
        columns={columns}
        rows={links}
        rowKey={(l) => l.url}
        empty={{ icon: <LinkIcon />, title: 'This email has no links' }}
      />
    </ErpSection>
  );
}
