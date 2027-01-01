import { useId, useState, type ReactNode } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ChevronDownIcon, ChevronRightIcon } from 'lucide-react';
import { chromeText, cn, focusRing, INPUT_CLS, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { countOf, formatCount } from '@erp/kit/format';
import { sectionDocs, sectionNodes } from '../lib/catalogIndex';
import { docsPaths } from '../lib/paths';
import { DOC_GROUPS, sectionsIn } from '../lib/sections';
import { ancestorKeys, flattenTree, type DocTreeNode } from '../lib/tree';

function TreeNodes({
  nodes,
  activeId,
  open,
  toggle,
  depth,
}: {
  readonly nodes: readonly DocTreeNode[];
  readonly activeId: string;
  readonly open: ReadonlySet<string>;
  readonly toggle: (key: string) => void;
  readonly depth: number;
}) {
  return (
    <ul className={cn('flex flex-col gap-px', depth > 0 && 'ms-2.5 border-s border-edge ps-1.5')}>
      {nodes.map((node) => {
        if (node.kind === 'doc') {
          const current = node.id === activeId;
          return (
            <li key={node.id}>
              <Link
                to={docsPaths.doc(node.id)}
                aria-current={current ? 'page' : undefined}
                className={cn(
                  chromeText.sm,
                  focusRing,
                  RADIUS_CTRL,
                  'block px-2 py-1 leading-snug',
                  current
                    ? 'bg-[var(--eh-soft-2)] font-medium text-[var(--eh-ink)]'
                    : 'text-ink2 hover:bg-panel2 hover:text-ink',
                )}
              >
                {node.label}
              </Link>
            </li>
          );
        }
        const expanded = open.has(node.key);
        const count = flattenTree(node.children).length;
        return (
          <li key={node.key}>
            <button
              tabIndex={0}
              type="button"
              aria-expanded={expanded}
              onClick={() => toggle(node.key)}
              className={cn(
                chromeText.sm,
                focusRing,
                RADIUS_CTRL,
                'flex w-full items-center gap-1 px-2 py-1 text-start font-medium text-ink hover:bg-panel2',
              )}
            >
              <ChevronRightIcon
                aria-hidden="true"
                className={cn(
                  'size-3.5 shrink-0 text-ink3 transition-transform motion-reduce:transition-none rtl:-scale-x-100',
                  expanded && 'rotate-90 rtl:-rotate-90',
                )}
              />
              <span className="min-w-0 flex-1 truncate">{node.label}</span>
              <span aria-hidden="true" className={cn(chromeText.xs, 'erp-num text-ink3')}>
                {formatCount(count)}
              </span>
              <span className="sr-only">, {countOf(count, 'page')}</span>
            </button>
            {expanded && (
              <TreeNodes
                nodes={node.children}
                activeId={activeId}
                open={open}
                toggle={toggle}
                depth={depth + 1}
              />
            )}
          </li>
        );
      })}
    </ul>
  );
}

/** A section's doc tree (the Docusaurus sidebar) with a switcher between sections. */
export function DocSidebar({
  sectionId,
  activeId,
  headerAction,
}: {
  readonly sectionId: string;
  readonly activeId: string;
  /** A control beside the "Section" label (the reader's hide button). */
  readonly headerAction?: ReactNode;
}) {
  const navigate = useNavigate();
  const selectId = useId();
  const nodes = sectionNodes(sectionId);
  const [opened, setOpened] = useState<ReadonlySet<string>>(() => new Set());
  const [closed, setClosed] = useState<ReadonlySet<string>>(() => new Set());
  const ancestors = new Set(ancestorKeys(activeId));
  const open = new Set<string>([...opened, ...[...ancestors].filter((key) => !closed.has(key))]);
  const toggle = (key: string) => {
    const isOpen = open.has(key);
    setOpened((prev) => {
      const next = new Set(prev);
      if (isOpen) next.delete(key);
      else next.add(key);
      return next;
    });
    setClosed((prev) => {
      const next = new Set(prev);
      if (isOpen) next.add(key);
      else next.delete(key);
      return next;
    });
  };

  return (
    <div className="flex min-h-0 flex-col gap-2">
      <div>
        <div className="mb-1 flex items-center justify-between gap-2">
          <label
            htmlFor={selectId}
            className={cn(chromeText.xs, 'block font-semibold tracking-wide text-ink3 uppercase')}
          >
            Section
          </label>
          {headerAction}
        </div>
        <div className="relative flex items-center">
          <select
            id={selectId}
            name="doc-section"
            value={sectionId}
            onChange={(event) => {
              const first = sectionDocs(event.target.value)[0];
              if (first) void navigate(docsPaths.doc(first));
            }}
            className={cn(INPUT_CLS, 'cursor-pointer appearance-none pe-8')}
          >
            {DOC_GROUPS.map((group) => (
              <optgroup key={group} label={group}>
                {sectionsIn(group).map((section) => (
                  <option key={section.id} value={section.id}>
                    {section.label}
                  </option>
                ))}
              </optgroup>
            ))}
          </select>
          <ChevronDownIcon
            aria-hidden="true"
            className="pointer-events-none absolute end-2.5 size-3.5 text-ink3"
          />
        </div>
      </div>
      <nav aria-label="Docs in this section" className="min-h-0">
        <PanelBoundary what="the docs in this section" bare resetKeys={[activeId]}>
          <TreeNodes nodes={nodes} activeId={activeId} open={open} toggle={toggle} depth={0} />
        </PanelBoundary>
      </nav>
    </div>
  );
}
