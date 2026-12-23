import { CheckCircle2Icon, DownloadIcon, LayoutTemplateIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, RADIUS_CTRL, RADIUS_SHELL } from '@linearbits/sdk/ui';
import { countOf, formatCount } from '@erp/kit/format';
import { triggerColumnLabel } from '../lib/stepKinds';
import { TEMPLATE_SOURCE_LABELS, type WorkflowTemplate } from '../lib/templates';
import { KIND_VISUALS, stepIcon, stepSummary } from './visuals';

const SHOWN_STEPS = 6;

/** For a LinearBits library template: installed already, or how to install it. */
interface TemplateInstall {
  readonly installed: boolean;
  readonly busy: boolean;
  readonly onInstall: () => void;
}

export interface TemplateItemProps {
  readonly template: WorkflowTemplate;
  readonly canUse: boolean;
  readonly busy: boolean;
  readonly disabled: boolean;
  readonly onUse: () => void;
  readonly install?: TemplateInstall | undefined;
}

function startsWith(template: WorkflowTemplate): string {
  const trigger = template.steps.find((step) => step.kind === 'trigger');
  return trigger ? stepSummary('trigger', trigger.data) : triggerColumnLabel(template.trigger);
}

const actionSteps = (template: WorkflowTemplate) =>
  template.steps.filter((step) => step.kind !== 'trigger');

function TemplateTile({ size }: { readonly size: 'sm' | 'md' }) {
  return (
    <span
      aria-hidden="true"
      className={cn(
        RADIUS_CTRL,
        'grid shrink-0 place-items-center',
        size === 'md' ? 'size-8' : 'size-7',
        KIND_VISUALS.trigger.tile,
      )}
    >
      <LayoutTemplateIcon className={size === 'md' ? 'size-4' : 'size-3.5'} />
    </span>
  );
}

function SourceChip({ template }: { readonly template: WorkflowTemplate }) {
  return (
    <Chip tone={template.source === 'builtin' ? 'default' : 'accent'} icon={null}>
      {TEMPLATE_SOURCE_LABELS[template.source]}
    </Chip>
  );
}

/** Install (library templates) and Use, aligned to the end of a card or row. */
function TemplateActions({ template, canUse, busy, disabled, onUse, install }: TemplateItemProps) {
  return (
    <span className="ms-auto flex shrink-0 items-center gap-2">
      {install &&
        (install.installed ? (
          <span className={cn(chromeText.xs, 'inline-flex items-center gap-1 text-good')}>
            <CheckCircle2Icon aria-hidden="true" className="size-3.5" />
            In your workspace
          </span>
        ) : (
          <Btn
            variant="ghost"
            disabled={disabled}
            loading={install.busy}
            aria-label={`Install ${template.name} into the workspace`}
            title="Add it to the workspace's own templates, for every company"
            icon={<DownloadIcon aria-hidden="true" className="size-3.5" />}
            onClick={install.onInstall}
          >
            {install.busy ? 'Installing…' : 'Install'}
          </Btn>
        ))}
      {canUse && (
        <Btn
          variant="primary"
          disabled={disabled && !busy}
          loading={busy}
          aria-label={`Use template ${template.name}`}
          onClick={onUse}
        >
          {busy ? 'Creating…' : 'Use template'}
        </Btn>
      )}
    </span>
  );
}

/** A template as a card: what starts it, what it does, its steps at a glance. */
export function TemplateCard(props: TemplateItemProps) {
  const { template } = props;
  const actions = actionSteps(template);
  return (
    <li
      className={cn(
        RADIUS_SHELL,
        'flex flex-col gap-3 border border-edge bg-panel p-[var(--erp-panel-pad,0.75rem)]',
      )}
    >
      <div className="flex items-start gap-2">
        <TemplateTile size="md" />
        <div className="min-w-0 flex-1">
          <h2 className={cn(chromeText.sm, 'font-semibold text-ink')}>{template.name}</h2>
          <p className={cn(chromeText.xs, 'truncate text-ink3')}>{startsWith(template)}</p>
        </div>
        <SourceChip template={template} />
      </div>
      {template.description && (
        <p className={cn(chromeText.sm, 'line-clamp-3 text-ink2')}>{template.description}</p>
      )}
      {actions.length > 0 && (
        <ol
          className="flex flex-wrap items-center gap-1"
          aria-label={countOf(actions.length, 'step')}
        >
          {actions.slice(0, SHOWN_STEPS).map((step) => {
            const Icon = stepIcon(step.kind, step.data);
            return (
              <li
                key={step.id}
                title={step.title}
                className={cn(
                  RADIUS_CTRL,
                  'grid size-7 place-items-center',
                  KIND_VISUALS[step.kind].tile,
                )}
              >
                <Icon aria-hidden="true" className="size-3.5" />
                <span className="sr-only">{step.title}</span>
              </li>
            );
          })}
          {actions.length > SHOWN_STEPS && (
            <li className={cn(chromeText.xs, 'px-1 text-ink3')}>
              {`+${formatCount(actions.length - SHOWN_STEPS)} more`}
            </li>
          )}
        </ol>
      )}
      <div className="mt-auto flex items-center gap-2 pt-1">
        {template.tags.length > 0 && (
          <span className={cn(chromeText.xs, 'min-w-0 flex-1 truncate text-ink3')}>
            {template.tags.slice(0, 3).join(' · ')}
          </span>
        )}
        <TemplateActions {...props} />
      </div>
    </li>
  );
}

/** A template as one compact row of a list: name, trigger, source, step count, actions. */
export function TemplateRow(props: TemplateItemProps) {
  const { template } = props;
  const steps = actionSteps(template).length;
  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1.5 px-[var(--erp-panel-pad,0.75rem)] py-2">
      <TemplateTile size="sm" />
      <div className="min-w-[12rem] flex-1">
        <h2 className={cn(chromeText.sm, 'truncate font-semibold text-ink')}>{template.name}</h2>
        <p
          className={cn(chromeText.xs, 'truncate text-ink3')}
          title={template.description || undefined}
        >
          {startsWith(template)}
        </p>
      </div>
      <SourceChip template={template} />
      <span className={cn(chromeText.xs, 'erp-num w-14 text-ink3')}>{countOf(steps, 'step')}</span>
      <TemplateActions {...props} />
    </li>
  );
}
