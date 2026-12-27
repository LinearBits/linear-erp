import { ArrowRightIcon } from 'lucide-react';
import { Btn, Chip } from '@linearbits/sdk/ui';
import type { RuleProblem } from '../decision-table/ruleProblems';

const leadsSomewhere = (problem: RuleProblem) =>
  Boolean(problem.cell ?? problem.step?.nodeId ?? problem.leftovers);

/** Things to put right in a rule, each with a way to the place it is about. */
export function LogicProblems({
  problems,
  label,
  onGo,
}: {
  readonly problems: readonly RuleProblem[];
  readonly label: string;
  /** Leads to the cell, the step or the tables a problem is about. */
  readonly onGo: (problem: RuleProblem) => void;
}) {
  return (
    <ul aria-label={label} className="m-0 grid list-none gap-1.5 p-0">
      {problems.map((problem, index) => {
        const named = problem.place !== '' && !problem.message.startsWith(problem.place);
        return (
          <li
            key={`${problem.place}:${index}`}
            className="flex flex-wrap items-start justify-between gap-x-3 gap-y-1 text-sm"
          >
            <span className="flex min-w-0 flex-1 basis-60 items-start gap-2">
              <Chip tone={problem.severity === 'error' ? 'bad' : 'warn'} icon={null}>
                {problem.severity === 'error' ? 'To put right' : 'Worth a look'}
              </Chip>
              <span className="min-w-0 wrap-anywhere text-ink">
                {named && <span className="font-medium">{problem.place}: </span>}
                {problem.message}
              </span>
            </span>
            {leadsSomewhere(problem) && (
              <Btn
                size="xs"
                variant="ghost"
                icon={<ArrowRightIcon aria-hidden="true" className="size-3 rtl:rotate-180" />}
                aria-label={
                  problem.leftovers
                    ? 'Show the tables that are not used'
                    : `Show ${problem.place || 'where it is'}`
                }
                onClick={() => onGo(problem)}
              >
                Show it
              </Btn>
            )}
          </li>
        );
      })}
    </ul>
  );
}
