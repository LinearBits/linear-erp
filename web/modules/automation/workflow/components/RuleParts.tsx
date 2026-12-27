import { GitBranchIcon, SlidersIcon, Table2Icon } from 'lucide-react';
import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { erpModulePath } from '@erp/erpPaths';
import { useModuleTitle } from '@erp/components/registryContext';
import { humanize } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import {
  isCustomRule,
  sourceLabel,
  type LogicRule,
  type LogicTemplate,
  type RuleSource,
} from '../lib/logicCatalog';

const SOURCE_TONE: Readonly<Record<RuleSource, 'accent' | 'good' | 'muted'>> = {
  company: 'accent',
  tenant: 'good',
  platform: 'muted',
};

/** A rule in the catalog: its key, whose version is live, and how many starters it has. */
export function RuleCard({
  rule,
  templateCount,
  onOpen,
}: {
  readonly rule: LogicRule;
  readonly templateCount: number;
  readonly onOpen: () => void;
}) {
  return (
    <li>
      <button
        tabIndex={0}
        type="button"
        onClick={onOpen}
        className={cn(
          focusRing,
          'flex h-full w-full flex-col gap-1.5 rounded-[var(--radius)] border border-edge bg-panel p-[var(--erp-panel-pad,0.75rem)] text-start hover:border-[var(--eh-line)] hover:bg-[var(--eh-soft)]',
        )}
      >
        <span className="flex min-w-0 items-start gap-2">
          <span
            aria-hidden="true"
            className="grid size-7 shrink-0 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]"
          >
            {rule.representation === 'table' ? (
              <Table2Icon className="size-3.5" />
            ) : (
              <GitBranchIcon className="size-3.5" />
            )}
          </span>
          <span className="min-w-0 flex-1">
            <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
              {rule.title}
            </span>
            <span className={cn(chromeText.xs, 'block truncate font-mono text-ink3')}>
              {rule.key}
            </span>
          </span>
        </span>
        {rule.description && (
          <span className={cn(chromeText.xs, 'line-clamp-2 text-ink2')}>{rule.description}</span>
        )}
        <span className="mt-auto flex flex-wrap items-center gap-1.5 pt-1">
          <Chip tone={SOURCE_TONE[rule.source]} icon={null}>
            {isCustomRule(rule) ? 'Custom table' : sourceLabel(rule.source)}
          </Chip>
          {rule.hasUnpublishedChanges ? (
            <Chip tone="warn">Unpublished changes</Chip>
          ) : !rule.published ? (
            <Chip tone="warn">Draft</Chip>
          ) : null}
          {templateCount > 0 && (
            <span className={cn(chromeText.xs, 'ms-auto text-ink3 tabular-nums')}>
              {countOf(templateCount, 'starter')}
            </span>
          )}
        </span>
      </button>
    </li>
  );
}

function FieldChips({
  label,
  fields,
}: {
  readonly label: string;
  readonly fields: readonly string[];
}) {
  return (
    <div>
      <h3 className={cn(chromeText.xs, 'mb-1 font-semibold text-ink2')}>{label}</h3>
      <div className="flex flex-wrap gap-1">
        {fields.length === 0 ? (
          <span className={cn(chromeText.xs, 'text-ink3')}>—</span>
        ) : (
          fields.map((f) => (
            <Chip key={f} tone="default" mono icon={null}>
              {f}
            </Chip>
          ))
        )}
      </div>
    </div>
  );
}

/** One rule in detail: facts, the fields it reads and decides, its starters, and a way to the studio. */
export function RuleSheet({
  rule,
  templates,
  onClose,
}: {
  readonly rule: LogicRule | null;
  readonly templates: readonly LogicTemplate[];
  readonly onClose: () => void;
}) {
  const moduleTitle = useModuleTitle();
  const facts: readonly (readonly [string, string])[] = rule
    ? [
        ['Module', isCustomRule(rule) ? 'Custom tables' : moduleTitle(rule.module)],
        ['Runs as', rule.representation ? humanize(rule.representation) : '—'],
        ['Live version', isCustomRule(rule) ? 'Custom table' : sourceLabel(rule.source)],
        ['Status', rule.hasUnpublishedChanges ? 'Unpublished changes' : humanize(rule.status)],
      ]
    : [];
  return (
    <Sheet
      open={rule !== null}
      onClose={onClose}
      title={rule?.title ?? 'Rule'}
      subtitle={rule?.key}
    >
      {rule && (
        <ErpStack>
          {rule.description && <p className={cn(chromeText.sm, 'text-ink2')}>{rule.description}</p>}
          <dl className="m-0 grid grid-cols-2 gap-2">
            {facts.map(([label, value]) => (
              <div
                key={label}
                className="rounded-[var(--radius)] border border-edge bg-panel2 px-2.5 py-1.5"
              >
                <dt className={cn(chromeText.xs, 'text-ink3')}>{label}</dt>
                <dd className={cn(chromeText.sm, 'm-0 font-medium text-ink')}>{value}</dd>
              </div>
            ))}
          </dl>
          {(rule.inputs.length > 0 || rule.outputs.length > 0) && (
            <section
              aria-label="What the rule reads and decides"
              className="grid gap-3 sm:grid-cols-2"
            >
              <FieldChips label="Reads" fields={rule.inputs} />
              <FieldChips label="Decides" fields={rule.outputs} />
            </section>
          )}
          <ErpStack as="section" tight aria-label="Starter templates">
            <h3 className={cn(chromeText.xs, 'font-semibold text-ink2')}>Starter templates</h3>
            {templates.length === 0 ? (
              <p className={cn(chromeText.xs, 'text-ink3')}>No starter templates for this rule.</p>
            ) : (
              <ul className="flex flex-col divide-y divide-edge rounded-[var(--radius)] border border-edge">
                {templates.map((t) => (
                  <li key={t.id} className="flex flex-col gap-1 px-3 py-2">
                    <span className="flex flex-wrap items-center gap-1.5">
                      <span className={cn(chromeText.sm, 'font-medium text-ink')}>{t.name}</span>
                      {t.source && (
                        <Chip tone="muted" icon={null}>
                          {humanize(t.source)}
                        </Chip>
                      )}
                      {t.hasTable && (
                        <Chip tone="accent" icon={null}>
                          Decision table
                        </Chip>
                      )}
                      {t.hasGraph && (
                        <Chip tone="accent" icon={null}>
                          Flow
                        </Chip>
                      )}
                      {!t.installable && (
                        <Chip tone="good" icon={null}>
                          Applies already
                        </Chip>
                      )}
                    </span>
                    {t.description && (
                      <span className={cn(chromeText.xs, 'text-ink3')}>{t.description}</span>
                    )}
                  </li>
                ))}
              </ul>
            )}
            <p className={cn(chromeText.xs, 'text-ink3')}>
              Installing a starter replaces the company’s rule tables at once, or open the rule
              studio to simulate inputs, manage decision tables, and publish.
            </p>
            <ButtonLink
              to={`${erpModulePath('workflow', 'logic-studio')}?rule=${encodeURIComponent(rule.key)}`}
              icon={<SlidersIcon aria-hidden="true" className="size-3.5" />}
              className="self-start"
            >
              Open in Logic Studio
            </ButtonLink>
          </ErpStack>
        </ErpStack>
      )}
    </Sheet>
  );
}
