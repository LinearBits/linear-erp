// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { createAppRuntime } from '@/lib/runtime/createAppRuntime';
import { RuntimeProvider } from '@/lib/runtime/RuntimeContext';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { bootStudio } from '../../frame/studioSession';
import { createElement } from '../../lib/elementFactory';
import { useProjectStore } from '../../store/projectStore';
import EditorPage from '../../pages/EditorPage';

const broken = vi.hoisted(() => ({ canvas: true, inspector: true }));
const sheetLoaded = vi.hoisted(() => vi.fn());

vi.mock('../sheet/SheetPreview', () => {
  sheetLoaded();
  return { SheetPreview: () => <p>Print sheet ready</p> };
});

vi.mock('../canvas/CanvasWorkspace', () => ({
  CanvasWorkspace: () => {
    if (broken.canvas) throw new Error('React Flow failed');
    return <p>Canvas ready</p>;
  },
}));

vi.mock('../inspector/InspectorPanel', () => ({
  InspectorPanel: () => {
    if (broken.inspector) throw new Error('Inspector failed');
    return <p>Inspector ready</p>;
  },
}));

beforeAll(() => {
  window.matchMedia ??= ((query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    addListener: () => undefined,
    removeListener: () => undefined,
    dispatchEvent: () => false,
  })) as typeof window.matchMedia;
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

function openStudio() {
  const runtime = createAppRuntime();
  bootStudio(runtime);
  useProjectStore.getState().addLabel({
    name: 'Test label',
    templateId: 'tpl:blue',
    size: { widthMm: 60, heightMm: 30, sizeId: 'shelf-60x30' },
    productId: null,
    background: { fill: '#ffffff' },
    elements: [],
  });
  return render(
    <RuntimeProvider runtime={runtime}>
      <MemoryRouter basename="/erp" initialEntries={['/erp/price-tags/editor']}>
        <EditorPage />
      </MemoryRouter>
    </RuntimeProvider>,
  );
}

describe('studio regions', () => {
  it('keeps the toolbar and panels working when the canvas or the properties panel breaks', () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    openStudio();
    expect(screen.getByText('This canvas can’t be shown.')).toBeTruthy();
    expect(screen.getByText('This properties panel can’t be shown.')).toBeTruthy();
    expect(document.querySelector('.erp-price-tags .editor .toolbar')).not.toBeNull();
    expect(screen.getByRole('heading', { level: 1, name: 'Studio' })).toBeTruthy();
  });

  it('draws the properties panel again once the selection changes', () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    broken.canvas = false;
    broken.inspector = true;
    openStudio();
    expect(screen.getByText('This properties panel can’t be shown.')).toBeTruthy();
    broken.inspector = false;
    act(() => useProjectStore.setState({ selectedElementIds: ['picked-element'] }));
    expect(screen.getByText('Inspector ready')).toBeTruthy();
    expect(screen.queryByText('This properties panel can’t be shown.')).toBeNull();
  });

  it('opens Element properties with Ctrl+I on a layout that types another script', async () => {
    broken.canvas = false;
    broken.inspector = false;
    openStudio();
    const nodeId = useProjectStore.getState().nodes[0]!.id;
    act(() =>
      useProjectStore
        .getState()
        .addElement(nodeId, createElement('text', { labelWidthMm: 60, labelHeightMm: 30 })),
    );

    fireEvent.keyDown(document.body, { key: 'ه', code: 'KeyI', ctrlKey: true });
    expect(await screen.findByRole('dialog', { name: 'Element properties' })).toBeTruthy();
  });

  it('keeps the search text when Find and replace is closed and reopened', async () => {
    broken.canvas = false;
    broken.inspector = false;
    openStudio();
    const find = () =>
      fireEvent.keyDown(document.body, { code: 'KeyF', key: 'F', ctrlKey: true, shiftKey: true });

    find();
    const input = await screen.findByLabelText('Find');
    fireEvent.change(input, { target: { value: 'sale' } });
    fireEvent.click(screen.getByRole('button', { name: 'Close find and replace' }));
    expect(screen.queryByLabelText('Find')).toBeNull();

    find();
    expect(await screen.findByDisplayValue('sale')).toBeTruthy();
  });

  it('loads the print sheet only when selected and keeps the design view available', async () => {
    broken.canvas = false;
    broken.inspector = false;
    openStudio();
    expect(screen.getByText('Canvas ready')).toBeTruthy();
    expect(sheetLoaded).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole('tab', { name: 'Print sheet' }));
    expect(screen.getByText('Loading print sheet…').getAttribute('role')).toBe('status');
    expect(await screen.findByText('Print sheet ready')).toBeTruthy();
    expect(sheetLoaded).toHaveBeenCalledOnce();

    fireEvent.click(screen.getByRole('tab', { name: 'Design' }));
    expect(screen.getByText('Canvas ready')).toBeTruthy();
    expect(screen.queryByText('Print sheet ready')).toBeNull();
  });
});
