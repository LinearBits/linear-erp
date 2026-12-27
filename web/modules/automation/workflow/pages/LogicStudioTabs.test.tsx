// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { LogicTemplate } from '../lib/logicCatalog';

const mocks = vi.hoisted(() => ({ saveLogicTemplate: vi.fn(async () => undefined) }));
vi.mock('../lib/logicStudio', async (original) => ({
  ...(await original<object>()),
  saveLogicTemplate: mocks.saveLogicTemplate,
}));

import { SimulatorTab } from './LogicStudioTabs';

const TEMPLATE: LogicTemplate = {
  id: 'variant:pricing.resolve.simple',
  logicKey: 'pricing.resolve',
  name: 'Simple pricing',
  description: '',
  module: 'pricing',
  source: 'variant',
  tags: [],
  hasGraph: true,
  hasTable: false,
  installable: true,
};

const READ = { error: null, loading: false, reload: () => undefined };

function renderSimulator(mayEdit: boolean, templates: readonly LogicTemplate[]) {
  render(
    <SimulatorTab
      ruleKey="pricing.resolve"
      input="{}"
      result={null}
      templates={templates}
      definition={{}}
      definitionRead={READ}
      mayEdit={mayEdit}
      busy={false}
      evaluating={null}
      onInput={vi.fn()}
      onEvaluate={vi.fn()}
      onInstall={vi.fn()}
    />,
  );
}

afterEach(cleanup);

describe('SimulatorTab', () => {
  // A tenant default already applies to every company: the server refuses to install it.
  it('offers Install only on templates that can be installed', () => {
    renderSimulator(true, [
      TEMPLATE,
      { ...TEMPLATE, id: 'tenant-tier:1', name: 'Tenant default', installable: false },
    ]);
    expect(screen.getByRole('button', { name: 'Install Simple pricing' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Install Tenant default' })).toBeNull();
    expect(screen.getByText('Applies already')).toBeTruthy();
  });

  it('lets a reader of the rules neither run nor install them', () => {
    renderSimulator(false, [TEMPLATE]);
    expect(screen.queryByRole('button', { name: 'Install Simple pricing' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Simulate' }).hasAttribute('disabled')).toBe(true);
    expect(screen.getByRole('button', { name: 'Execute' }).hasAttribute('disabled')).toBe(true);
    expect(screen.queryByRole('button', { name: 'Save as template' })).toBeNull();
  });

  it('saves the rule as a template under its own name', async () => {
    renderSimulator(true, []);
    fireEvent.click(screen.getByRole('button', { name: 'Save as template' }));
    const sheet = screen.getByRole('dialog', { name: 'Save as template' });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Save as template' }));
    expect(mocks.saveLogicTemplate).not.toHaveBeenCalled();
    expect(within(sheet).getByText('Name the template')).toBeTruthy();
    fireEvent.change(within(sheet).getByRole('textbox', { name: /Name/ }), {
      target: { value: 'Sale season' },
    });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Save as template' }));
    expect(mocks.saveLogicTemplate).toHaveBeenCalledWith('pricing.resolve', 'Sale season', '');
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  });
});
