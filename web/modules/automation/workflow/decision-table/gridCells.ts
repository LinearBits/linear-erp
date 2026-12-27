import { firstControl } from '@linearbits/sdk/ui';
import type { ColumnSide } from './gridEdit';
import type { TableProblem } from './problems';

/** The cell's mark in the page, by which a listed problem is led to it. Row 0 is the heading. */
export const cellKey = (row: number, side: ColumnSide, field: string): string =>
  `${row}|${side}|${field}`;

export const ROW_MARK = 'data-rule-row';
/** On a step of a tree that is read out. */
export const STEP_MARK = 'data-rule-step';

const rowKey = (row: number) => `${row}`;
export const rowMark = (row: number) => ({ [ROW_MARK]: rowKey(row) });

/** Moves to where a problem is: its cell, its row, or the table. */
export function goToProblem(root: HTMLElement, problem: TableProblem): void {
  const { row, side, field } = problem;
  const wanted = side && field ? cellKey(row, side, field) : null;
  const cell =
    (wanted
      ? [...root.querySelectorAll<HTMLElement>('[data-rule-cell]')].find(
          (el) => el.dataset['ruleCell'] === wanted,
        )
      : undefined) ??
    [...root.querySelectorAll<HTMLElement>('[data-rule-row]')].find(
      (el) => el.dataset['ruleRow'] === rowKey(row),
    );
  const control =
    cell?.querySelector<HTMLElement>('[aria-invalid="true"]') ??
    cell?.querySelector<HTMLElement>('select, input, button') ??
    firstControl(root);
  control?.scrollIntoView?.({ block: 'center', inline: 'nearest' });
  control?.focus({ preventScroll: true });
}
