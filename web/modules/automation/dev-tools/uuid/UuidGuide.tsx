import { useState } from 'react';
import { ChevronDownIcon } from 'lucide-react';
import { chromeText, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { CopyButton } from '@erp/components/CopyButton';
import { ErpStack, ErpSwitch, SplitView } from '@erp/components/PageKit';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import {
  CAPABILITIES,
  COLLISION_ODDS,
  EXAMPLE_UUID,
  FAQ,
  FORMAT_EXAMPLES,
  LIMITS,
  STEPS,
  V7_LAYOUT,
  VERSION_ROWS,
} from './guide-content';
import {
  BULLETS,
  Bullets,
  CELL,
  CODE,
  FaqList,
  GuideContents,
  GuideSection,
  P,
  Rfc9562Link,
  TABLE,
  TD,
  TH,
} from './guide-parts';

/** The UUID reference: foldable sections beside a hideable "On this page" index. */
export function UuidGuide() {
  const [answersOpen, setAnswersOpen] = useScreenPref<boolean>('faq-answers', true);
  const [property, setProperty] = useState('');
  const versions = VERSION_ROWS.filter(
    (row) => !property || (property === 'sortable' ? row.sortable : row.deterministic) === 'Yes',
  );
  return (
    <SplitView
      inspectorTitle="On this page"
      inspector={<GuideContents />}
      width="16rem"
      inspectorPrint="hide"
    >
      <ErpStack className="uuid-guide">
        <GuideSection id="how-to" count={STEPS.length}>
          <ol className={cn(BULLETS, 'gap-2.5')}>
            {STEPS.map((step, index) => (
              <li className="grid grid-cols-[1.5rem_minmax(0,1fr)] gap-2.5" key={step}>
                <span className="mt-px grid size-6 place-items-center rounded-full bg-[var(--eh-soft)] font-mono text-[12px] font-bold text-[var(--eh-ink)]">
                  {index + 1}
                </span>
                <span>{step}</span>
              </li>
            ))}
          </ol>
        </GuideSection>

        <GuideSection
          id="versions"
          count={versions.length}
          actions={
            <div className="relative inline-flex max-w-full items-center">
              <select
                id="uuid-guide-version-filter"
                name="version-filter"
                aria-label="Filter UUID versions"
                value={property}
                onChange={(event) => setProperty(event.target.value)}
                className={cn(INPUT_CLS, 'erp-select max-w-full appearance-none pe-8')}
              >
                <option value="">All versions</option>
                <option value="sortable">Sortable</option>
                <option value="deterministic">Deterministic</option>
              </select>
              <ChevronDownIcon
                aria-hidden="true"
                className="pointer-events-none absolute end-2.5 size-3.5 text-ink3"
              />
            </div>
          }
        >
          <p className={P}>
            All eight layouts uuidForge generates, and when each is the right choice. Every one is
            defined by <Rfc9562Link />, which replaced RFC 4122 in May 2024.
          </p>
          <div className="overflow-x-auto">
            <table className={cn(TABLE, 'min-w-[640px]')} aria-label="UUID versions">
              <thead>
                <tr>
                  <th className={TH} scope="col">
                    Version
                  </th>
                  <th className={TH} scope="col">
                    What it encodes
                  </th>
                  <th className={TH} scope="col">
                    Sortable
                  </th>
                  <th className={TH} scope="col">
                    Deterministic
                  </th>
                  <th className={TH} scope="col">
                    Use it when
                  </th>
                </tr>
              </thead>
              <tbody>
                {versions.map((row) => (
                  <tr key={row.version}>
                    <th
                      className={cn(
                        CELL,
                        'text-start font-mono font-semibold text-[var(--eh-ink)]',
                      )}
                      scope="row"
                    >
                      {row.version}
                    </th>
                    <td className={TD}>{row.encodes}</td>
                    <td className={cn(TD, 'whitespace-nowrap')}>{row.sortable}</td>
                    <td className={cn(TD, 'whitespace-nowrap')}>{row.deterministic}</td>
                    <td className={TD}>{row.useWhen}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </GuideSection>

        <GuideSection id="anatomy">
          <p className={P}>
            Paste any UUID into the board and it is split into its actual fields. A version 7
            identifier lays its 128 bits out like this, in order:
          </p>
          <div className="overflow-x-auto">
            <table className={cn(TABLE, 'min-w-[420px]')} aria-label="Version 7 bit layout">
              <thead>
                <tr>
                  <th className={TH} scope="col">
                    Field
                  </th>
                  <th className={cn(TH, 'erp-num')} scope="col">
                    Bits
                  </th>
                  <th className={TH} scope="col">
                    Meaning
                  </th>
                </tr>
              </thead>
              <tbody>
                {V7_LAYOUT.map(([field, bits, meaning]) => (
                  <tr key={field}>
                    <th
                      className={cn(
                        CELL,
                        'text-start font-mono font-semibold text-[var(--eh-ink)]',
                      )}
                      scope="row"
                    >
                      {field}
                    </th>
                    <td className={cn(TD, 'erp-num font-mono')}>{bits}</td>
                    <td className={TD}>{meaning}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className={P}>
            The version and variant fields are the only two present in every RFC 9562 UUID, and they
            are what the decoder reads first. The variant bits sit at the start of the 17th hex
            digit, which is why a canonical UUID&apos;s fourth group almost always begins with 8, 9,
            a, or b.
          </p>
        </GuideSection>

        <GuideSection id="formats" count={FORMAT_EXAMPLES.length}>
          <p className={P}>
            One identifier, sixteen spellings. All of these are the same 128 bits — {EXAMPLE_UUID} —
            written the way different languages, databases, and wire formats expect.
          </p>
          <div className="overflow-x-auto">
            <table className={cn(TABLE, 'min-w-[560px]')} aria-label="Output formats">
              <thead>
                <tr>
                  <th className={TH} scope="col">
                    Format
                  </th>
                  <th className={TH} scope="col">
                    Example
                  </th>
                </tr>
              </thead>
              <tbody>
                {FORMAT_EXAMPLES.map(([label, value]) => (
                  <tr key={label}>
                    <th
                      className={cn(CELL, 'text-start font-medium whitespace-nowrap text-ink3')}
                      scope="row"
                    >
                      {label}
                    </th>
                    <td className={cn(TD, 'font-mono text-[12px] break-all')}>
                      {value} <CopyButton label={`Copy ${label} example`} value={value} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className={P}>
            One trap worth knowing: .NET&apos;s <code className={CODE}>Guid.ToByteArray()</code>{' '}
            returns the first three fields in little-endian order, so the bytes it produces are not
            in the same order as the digits you see. Round-tripping a GUID through raw bytes between
            .NET and almost anything else will scramble it unless you account for that.
          </p>
        </GuideSection>

        <GuideSection id="collisions">
          <p className={P}>
            A version 4 UUID has 122 random bits, or about 5.3×10<sup>36</sup> possible values. The
            chance that <em>n</em> of them contain at least one duplicate follows the birthday
            bound, p ≈ 1 − e
            <sup>
              −n(n−1)/2·2<sup>122</sup>
            </sup>
            . In round numbers:
          </p>
          <dl
            className={cn(
              chromeText.sm,
              'm-0 grid max-w-[75ch] grid-cols-[minmax(8rem,auto)_minmax(0,1fr)] gap-x-4 gap-y-1.5 text-ink2',
            )}
          >
            {COLLISION_ODDS.map(([odds, count]) => (
              <div className="contents" key={odds}>
                <dt className="font-semibold text-[var(--eh-ink)]">{odds}</dt>
                <dd className="m-0 font-mono text-[12px]">{count}</dd>
              </div>
            ))}
          </dl>
          <p className={P}>
            At a million UUIDs a second it would take roughly 85,000 years to reach even the 1%
            mark. In practice, real duplicate UUIDs almost never come from exhausting the space —
            they come from a weak random source, such as a library seeded from the clock or falling
            back to <code className={CODE}>Math.random()</code>.
          </p>
        </GuideSection>

        <GuideSection id="privacy">
          <p className={P}>
            Identifiers are generated locally with the Web Crypto API&apos;s{' '}
            <code className={CODE}>crypto.getRandomValues</code>. The generator can run offline
            after the tool has loaded.
          </p>
          <p className={P}>
            Pins, recent identifiers, history and preferences are stored locally and can sync to
            your account. Use the Settings panel to export or clear saved data.
          </p>
        </GuideSection>

        <GuideSection id="limits" count={LIMITS.length}>
          <Bullets items={LIMITS} dot="bg-ink3" />
        </GuideSection>

        <GuideSection
          id="faq"
          count={FAQ.length}
          actions={
            <ErpSwitch label="Show answers" checked={answersOpen} onChange={setAnswersOpen} />
          }
        >
          <FaqList key={String(answersOpen)} open={answersOpen} />
        </GuideSection>

        <GuideSection id="capabilities" count={CAPABILITIES.length}>
          <Bullets items={CAPABILITIES} dot="bg-[var(--eh)]" />
        </GuideSection>

        <footer className={cn(chromeText.xs, 'border-t border-edge pt-3 text-ink3')}>
          uuidForge follows{' '}
          <Rfc9562Link className={cn(focusRing, 'rounded-sm underline-offset-2 hover:underline')} />{' '}
          (May 2024), which obsoletes RFC 4122.
        </footer>
      </ErpStack>
    </SplitView>
  );
}
