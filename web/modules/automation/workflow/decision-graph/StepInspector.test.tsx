// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { GraphNode, SwitchNode } from './graph';
import { StepInspector } from './StepInspector';

const GATE: SwitchNode = {
  id: 'size',
  kind: 'switch',
  name: 'Order size',
  position: { x: 0, y: 0 },
  extra: {},
  hitPolicy: 'first',
  branches: [
    { id: 'big', condition: 'amount >= 1000' },
    { id: 'rest', condition: '' },
  ],
};

function inspect(step: GraphNode, readOnly = false) {
  const onChange = vi.fn();
  const onRemoveBranch = vi.fn();
  const onDelete = vi.fn();
  render(
    <StepInspector
      step={step}
      readOnly={readOnly}
      matchedRows={new Set()}
      onChange={onChange}
      onRemoveBranch={onRemoveBranch}
      onDelete={onDelete}
    />,
  );
  return { onChange, onRemoveBranch, onDelete };
}

afterEach(cleanup);

describe('StepInspector', () => {
  it('edits, moves and removes a switch’s branches', () => {
    const { onChange, onRemoveBranch } = inspect(GATE);
    fireEvent.change(screen.getByRole('textbox', { name: 'Branch 1' }), {
      target: { value: 'amount >= 500' },
    });
    const edited = onChange.mock.calls.at(-1)?.[0] as SwitchNode;
    expect(edited.branches.map((b) => b.condition)).toEqual(['amount >= 500', '']);

    fireEvent.click(screen.getByRole('button', { name: 'Move branch 2 up' }));
    const moved = onChange.mock.calls.at(-1)?.[0] as SwitchNode;
    expect(moved.branches.map((b) => b.id)).toEqual(['rest', 'big']);

    fireEvent.click(screen.getByRole('button', { name: 'Remove branch 1' }));
    expect(onRemoveBranch).toHaveBeenCalledWith(GATE, 'big');
  });

  it('adds a branch before a trailing otherwise branch', () => {
    const { onChange } = inspect(GATE);
    fireEvent.click(screen.getByRole('button', { name: 'Add branch' }));
    const added = onChange.mock.calls.at(-1)?.[0] as SwitchNode;
    expect(added.branches).toHaveLength(3);
    expect(added.branches.at(-1)?.id).toBe('rest');
  });

  it('offers a reader nothing to change', () => {
    inspect(GATE, true);
    expect(screen.queryByRole('button', { name: 'Add branch' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Delete Order size' })).toBeNull();
    expect((screen.getByRole('textbox', { name: 'Branch 1' }) as HTMLInputElement).disabled).toBe(
      true,
    );
  });
});
