import {
  CheckCircle2Icon,
  DownloadIcon,
  LayoutTemplateIcon,
  PencilIcon,
  StarIcon,
  Trash2Icon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, RADIUS_CTRL, RADIUS_SHELL } from '@linearbits/sdk/ui';
import { countOf, formatCount } from '@erp/kit/format';
import { triggerColumnLabel } from '../lib/stepKinds';
import { startsWith } from '../lib/templateOutline';
import {
  areaLabel,
  TEMPLATE_SOURCE_LABELS,
  templateAreas,
  type WorkflowTemplate,
} from '../lib/templates';
import { KIND_VISUALS, stepIcon } from './visuals';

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
  readonly starred: boolean;
  readonly disabled: boolean;
  /** Opens the steps, and for people who may create workflows the form to use it. */
  readonly onOpen: () => void;
  readonly onStar: (on: boolean) => void;
  readonly install?: TemplateInstall | undefined;
  /** Set for the company's own templates, for people who may change or delete them. */
  readonly onEdit?: (() => void) | undefined;
  readonly onDelete?: (() => void) | undefined;
}

const startLine = (template: WorkflowTemplate) =>
  startsWith(template) || triggerColumnLabel(template.trigger);

/** The areas a template belongs to, or its own tags when it belongs to none. */
function topics(template: WorkflowTemplate): string {
  const areas = templateAreas(template);
  const words =
    areas.length > 0 ? areas.map(areaLabel) : template.tags.filter((tag) => tag !== 'erp');
  return words.slice(0, 3).join(' · ');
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

function StarButton({ template, starred, onStar }: TemplateItemProps) {
  return (
    <Btn
      variant="quiet"
      size="xs"
      aria-pressed={starred}
      aria-label={`Star ${template.name}`}
      title={starred ? 'Remove star' : 'Star'}
      className={starred ? 'text-warn' : undefined}
      icon={<StarIcon aria-hidden="true" className={cn('size-3.5', starred && 'fill-current')} />}
      onClick={() => onStar(!starred)}
    />
  );
}

/** Edit and delete (the company's own), install (library), and use, at the end of a card or row. */
function TemplateActions(props: TemplateItemProps) {
  const { template, canUse, disabled, onOpen, install, onEdit, onDelete } = props;
  return (
    <span className="ms-auto flex shrink-0 items-center gap-1">
      <StarButton {...props} />
      {onEdit && (
        <Btn
          variant="quiet"
          size="xs"
          disabled={disabled}
          aria-label={`Edit ${template.name}`}
          title="Edit name"
          icon={<PencilIcon aria-hidden="true" className="size-3.5" />}
          onClick={onEdit}
        />
      )}
      {onDelete && (
        <Btn
          variant="quiet"
          size="xs"
          disabled={disabled}
          aria-label={`Delete ${template.name}`}
          title="Delete"
          icon={<Trash2Icon aria-hidden="true" className="size-3.5" />}
          onClick={onDelete}
        />
      )}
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
      <Btn
        variant={canUse ? 'primary' : 'ghost'}
        disabled={disabled}
        aria-label={canUse ? `Use template ${template.name}` : `See the steps of ${template.name}`}
        onClick={onOpen}
      >
        {canUse ? 'Use template' : 'See steps'}
      </Btn>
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
          <p className={cn(chromeText.xs, 'truncate text-ink3')}>{startLine(template)}</p>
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
      <div className="mt-auto flex flex-wrap items-center gap-2 pt-1">
        <span className={cn(chromeText.xs, 'min-w-0 flex-1 truncate text-ink3')}>
          {topics(template)}
        </span>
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
          {startLine(template)}
        </p>
      </div>
      <SourceChip template={template} />
      <span className={cn(chromeText.xs, 'erp-num w-14 text-ink3')}>{countOf(steps, 'step')}</span>
      <TemplateActions {...props} />
    </li>
  );
}
