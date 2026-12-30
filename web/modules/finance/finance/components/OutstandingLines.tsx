import { useState } from 'react';
import { Link } from 'react-router-dom';
import { BookOpenTextIcon } from 'lucide-react';
import { Btn, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { DataTable } from '@erp/components/DataTable';
import { SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpToolbar } from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { journalPath } from '../lib/links';
import type { OutstandingBankLine } from '../lib/bankSignOff';

export function OutstandingLines({
  lines,
  money,
  sign,
  decimals,
  title,
  disabled,
}: {
  readonly lines: readonly OutstandingBankLine[];
  readonly money: (value: number) => string;
  readonly sign: number;
  readonly decimals: number;
  readonly title: string;
  readonly disabled: boolean;
}) {
  const [query, setQuery] = useState('');
  const [timing, setTiming] = useState('');
  const term = query.trim().toLowerCase();
  const visible = lines.filter(
    (line) =>
      (!timing || (timing === 'later') === Boolean(line.later)) &&
      (!term ||
        [line.journal_number, line.description, line.reference, line.date].some((value) =>
          value?.toLowerCase().includes(term),
        )),
  );
  const filtered = Boolean(term || timing);
  return (
    <ErpSection
      title="Ledger lines not on the statement yet"
      count={visible.length}
      landmark
      actions={
        <ReportCsvButton
          title={'Outstanding bank lines ' + title}
          header={['Date', 'Journal', 'Reference', 'Description', 'Timing', 'Amount']}
          disabled={disabled || !visible.length}
          rows={() =>
            visible.map((line) => [
              line.date.slice(0, 10),
              line.journal_number,
              line.reference,
              line.description,
              line.later ? 'Booked after statement' : 'Awaiting statement',
              (line.amount * sign).toFixed(decimals),
            ])
          }
        />
      }
    >
      {lines.length > 0 && (
        <ErpToolbar
          label="Outstanding line filters"
          start={
            <>
              <SearchField
                label="Find outstanding lines"
                placeholder="Journal, reference or description"
                value={query}
                onChange={setQuery}
              />
              <select
                aria-label="Booking timing"
                className={cn(INPUT_CLS, 'w-auto')}
                value={timing}
                onChange={(e) => setTiming(e.target.value)}
              >
                <option value="">All lines</option>
                <option value="later">Booked after statement</option>
                <option value="earlier">Awaiting statement</option>
              </select>
              {filtered && (
                <Btn
                  variant="quiet"
                  onClick={() => {
                    setQuery('');
                    setTiming('');
                  }}
                >
                  Clear line filters
                </Btn>
              )}
            </>
          }
        />
      )}
      <DataTable<OutstandingBankLine>
        label="Ledger lines not on the statement yet"
        columns={[
          {
            key: 'date',
            header: 'Date',
            render: (l) => dayMediumLabel(l.date.slice(0, 10)) || '—',
          },
          {
            key: 'journal',
            header: 'Journal',
            render: (l) => (
              <Link
                to={journalPath(l.journal_id)}
                className={cn(
                  focusRing,
                  'rounded font-medium text-[var(--eh-ink)] hover:underline',
                  'font-mono',
                )}
              >
                {l.journal_number || 'Journal'}
              </Link>
            ),
          },
          {
            key: 'description',
            header: 'Description',
            render: (l) =>
              l.later ? `${l.description} (booked after the statement)` : l.description,
          },
          {
            key: 'amount',
            header: 'Amount',
            align: 'right',
            render: (l) => money(l.amount),
          },
        ]}
        rows={visible}
        rowKey={(l) => l.ledger_id}
        empty={{
          icon: <BookOpenTextIcon />,
          title: filtered
            ? 'No matching ledger lines'
            : 'The statement shows everything in the books',
        }}
      />
    </ErpSection>
  );
}
