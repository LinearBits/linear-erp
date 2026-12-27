import { useState } from 'react';
import { ZapIcon } from 'lucide-react';
import { Accordion, AccordionItem, Btn } from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { problemOf } from '../decision-table/literals';
import { scenarioInput, ScenarioRequest } from '../decision-table/ScenarioTest';
import { requestValues } from '../decision-table/trialValues';
import { LogicScenarioRunner } from './LogicScenarioRunner';
import type { RuleTrying } from './useRuleTry';

/** Trying a rule with JSON: what it is told, many cases at once, and a run that is kept. */
export function LogicTryForDevelopers({
  ruleKey,
  trying,
  sample,
  published,
  busy,
  onExecute,
}: {
  readonly ruleKey: string;
  readonly trying: RuleTrying;
  readonly sample: Readonly<Record<string, unknown>> | undefined;
  /** Something of the rule is in use, so it can be asked for real. */
  readonly published: boolean;
  readonly busy: boolean;
  /** Asks the version in use and keeps the run; resolves true once it answered. */
  readonly onExecute: (told: Readonly<Record<string, unknown>>) => Promise<boolean>;
}) {
  const [typed, setTyped] = useState<string | null>(null);
  const [asking, setAsking] = useState(false);
  const told = () => ({ ...trying.extra, ...requestValues(trying.fields, trying.values) });
  const problem = problemOf(told);
  const text = typed ?? (problem ? '{}' : JSON.stringify(told(), null, 2));
  const parsed = scenarioInput(text);
  const use = () => {
    if (!parsed) return;
    trying.tell(parsed);
    setTyped(null);
  };
  return (
    <Accordion>
      <AccordionItem title="For developers: JSON, many cases, and a run that is kept">
        <ErpStack>
          <ErpStack tight>
            <ScenarioRequest value={text} onChange={setTyped} />
            {typed !== null && (
              <div className="flex flex-wrap gap-2">
                <Btn size="xs" disabled={!parsed} onClick={use}>
                  Use it above
                </Btn>
                <Btn size="xs" variant="quiet" onClick={() => setTyped(null)}>
                  Discard what I typed
                </Btn>
              </div>
            )}
            <div>
              <Btn
                size="xs"
                variant="ghost"
                disabled={busy || !published || problem !== null || typed !== null}
                title={published ? undefined : 'Nothing of this rule is in use yet'}
                icon={<ZapIcon aria-hidden="true" className="size-3" />}
                onClick={() => setAsking(true)}
              >
                Ask the version in use
              </Btn>
            </div>
          </ErpStack>
          <LogicScenarioRunner ruleKey={ruleKey} sample={sample} disabled={busy} />
        </ErpStack>
        <ConfirmDialog
          open={asking}
          title="Ask the version in use?"
          body="This is not a try. The published rule runs with what is written above, does what its steps do, and the run is kept under “What it decided”."
          confirmLabel="Run it"
          busyLabel="Running…"
          tone="primary"
          busy={busy}
          onConfirm={() => void onExecute(told()).then((done) => done && setAsking(false))}
          onClose={() => setAsking(false)}
        />
      </AccordionItem>
    </Accordion>
  );
}
