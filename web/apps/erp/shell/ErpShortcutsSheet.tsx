import { useState } from 'react';
import { KeyboardIcon } from 'lucide-react';
import { chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { shortcutHint } from '@/lib/utils/keyboard';
import { ERP_NAV_CHORDS } from '@erp/kit/navChords';
import { usePageShortcuts } from '@erp/components/pageKeys';
import { ErpDialog } from '@erp/components/ErpDialog';

type ShortcutGroup = {
  readonly title: string;
  readonly keys: readonly (readonly [string, string])[];
};

const KEY_NAMES: Readonly<Record<string, string>> = {
  ' ': 'Space',
  Escape: 'Esc',
  ArrowLeft: '←',
  ArrowRight: '→',
  ArrowUp: '↑',
  ArrowDown: '↓',
};

function defaultGroups(): readonly ShortcutGroup[] {
  return [
    {
      title: 'Anywhere in the ERP',
      keys: [
        [shortcutHint('K'), 'Search & jump to any screen or start a record'],
        [shortcutHint('Z'), 'Undo the last reversible change'],
        ['[', 'Collapse or expand the sidebar'],
        ['?', 'Show these shortcuts'],
      ],
    },
    {
      title: 'Go to (press g then…)',
      keys: ERP_NAV_CHORDS.map((chord) => [`g ${chord.key}`, chord.label] as const),
    },
    {
      title: 'View',
      keys: [
        ['Shift D', 'Cycle density: compact, comfortable, spacious'],
        ['Shift W', 'Switch between full width and a centered page'],
        ['Shift K', 'Show or hide summary tiles'],
        ['Shift F', 'Focus mode: hide the sidebar'],
      ],
    },
    {
      title: 'On a list',
      keys: [
        ['/', 'Search the list'],
        [', / .', 'Previous or next page'],
        ['n', 'New record'],
        ['j / k', 'Move down or up the rows'],
        ['Enter', 'Open the highlighted row'],
        ['x', 'Tick the highlighted row (shift: every row since the last tick)'],
        [shortcutHint('C'), 'Copy the hovered table cell value'],
        ['Esc', 'Clear the search, or close a panel'],
      ],
    },
    {
      title: 'On a board',
      keys: [['Move to…', 'Each card has a menu to move it without dragging']],
    },
  ];
}

function ShortcutList({ groups }: { readonly groups: readonly ShortcutGroup[] }) {
  const [query, setQuery] = useState('');
  const words = query.toLocaleLowerCase().trim().split(/\s+/).filter(Boolean);
  const visible = groups
    .map((group) => ({
      ...group,
      keys: group.keys.filter(([key, description]) => {
        const text = `${group.title} ${key} ${description}`.toLocaleLowerCase();
        return words.every((word) => text.includes(word));
      }),
    }))
    .filter((group) => group.keys.length > 0);
  return (
    <div className="flex flex-col gap-4">
      <input
        type="search"
        aria-label="Find a keyboard shortcut"
        placeholder="Find a keyboard shortcut"
        value={query}
        onChange={(event) => setQuery(event.target.value)}
        className={cn(
          INPUT_CLS,
          'border-border-control bg-field hover:border-border-control-hover',
        )}
      />
      {visible.length === 0 ? (
        <p role="status" className={cn(chromeText.sm, 'wrap-anywhere text-ink3')}>
          No shortcuts match “{query.trim()}”.
        </p>
      ) : (
        <div className="grid grid-cols-1 items-start gap-4 md:grid-cols-2">
          {visible.map((group) => (
            <section key={group.title} className="min-w-0">
              <h3 className={cn(chromeText.xs, 'mb-1.5 font-semibold text-foreground-light')}>
                {group.title}
              </h3>
              <dl className="flex flex-col divide-y divide-border-muted rounded-[var(--radius)] border border-border-default bg-surface-100">
                {group.keys.map(([key, what]) => (
                  <div key={`${key}\u0000${what}`} className="flex items-center gap-3 px-3 py-1.5">
                    <dt className="w-24 shrink-0">
                      <kbd className="erp-kbd inline-flex min-h-[20px] min-w-[20px] items-center justify-center rounded border border-border-control bg-surface-75 px-1.5 font-mono text-[12px] leading-none text-foreground-light">
                        {key}
                      </kbd>
                    </dt>
                    <dd className={cn(chromeText.sm, 'm-0 min-w-0 wrap-anywhere text-ink2')}>
                      {what}
                    </dd>
                  </div>
                ))}
              </dl>
            </section>
          ))}
        </div>
      )}
    </div>
  );
}

/**
 * `?`: every ERP keyboard shortcut in a wide two-column dialog, led by the
 * labelled keys of the page on screen (`usePageKeys` with `{ run, label }`).
 */
export function ErpShortcutsSheet({
  open,
  onClose,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
}) {
  const page = usePageShortcuts();
  const defaults = defaultGroups();
  const groups: readonly ShortcutGroup[] =
    page.length === 0
      ? defaults
      : [
          {
            title: 'On this page',
            keys: page.map(({ key, label }) => [KEY_NAMES[key] ?? key, label] as const),
          },
          ...defaults,
        ];
  return (
    <ErpDialog
      open={open}
      size="xlarge"
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-100 text-ink2">
          <KeyboardIcon className="size-4" aria-hidden="true" />
        </span>
      }
      className="md:max-w-[min(64rem,calc(100vw-2rem))]"
      onClose={onClose}
      title="Keyboard shortcuts"
      subtitle="Linear ERP"
    >
      {open && <ShortcutList groups={groups} />}
    </ErpDialog>
  );
}
