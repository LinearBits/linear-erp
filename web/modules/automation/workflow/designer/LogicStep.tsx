import { ReplaceIcon } from 'lucide-react';
import { Accordion, AccordionItem, Btn, chromeText, cn, Hint } from '@linearbits/sdk/ui';
import { humanize } from '@erp/kit/entity';
import { useAutomationCatalog } from '../lib/automationCatalog';
import type { WorkflowNodeData } from '../lib/types';
import { JsonBlock } from '../components/JsonBlock';

/** A step no editor here covers: what it does, how it is set, and a way to put an action in its place. */
export function LogicStep({
  data,
  onReplace,
}: {
  readonly data: WorkflowNodeData;
  /** Absent for somebody who may not change the workflow. */
  readonly onReplace?: (() => void) | undefined;
}) {
  const catalog = useAutomationCatalog();
  const type = data.backendType ?? '';
  const known = catalog.data?.stepTypes[type];
  const settings = Object.fromEntries(
    (data.backend?.inputs ?? [])
      .filter((input) => input.value !== undefined && input.value !== null && input.value !== '')
      .map((input) => [input.name, input.value]),
  );
  return (
    <div className="flex flex-col gap-3">
      <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
        <span className="font-medium text-ink">{known?.name ?? humanize(type)}.</span>{' '}
        {known?.description}
      </p>
      <Hint>
        Its settings cannot be changed on this screen. It runs as it was set up, and you can move,
        rename and connect it. To do something else here, put an action in its place.
      </Hint>
      {onReplace && (
        <Btn
          variant="ghost"
          icon={<ReplaceIcon aria-hidden="true" className="size-3.5" />}
          onClick={onReplace}
        >
          Replace with an action
        </Btn>
      )}
      {Object.keys(settings).length > 0 && (
        <Accordion>
          <AccordionItem title="Its settings, for developers">
            <JsonBlock value={settings} label="Settings of this step" />
          </AccordionItem>
        </Accordion>
      )}
    </div>
  );
}
