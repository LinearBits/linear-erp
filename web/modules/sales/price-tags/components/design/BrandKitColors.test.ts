import { createElement, isValidElement, type ReactElement, type ReactNode } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ProjectState } from '../../store/projectStore';

// renderToStaticMarkup reads zustand's server snapshot, so state is fed directly.
const hoisted = vi.hoisted(() => ({
  state: null as unknown as ProjectState,
}));

vi.mock('../../store/projectStore', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../store/projectStore')>();
  const hook = (selector: (state: ProjectState) => unknown) => selector(hoisted.state);
  Object.assign(hook, actual.useProjectStore);
  return { ...actual, useProjectStore: hook };
});

const { emptyDoc } = await import('../../store/defaults');
const { useProjectStore } = await import('../../store/projectStore');
const { BrandKitPanel } = await import('./BrandKitPanel');
const { getTemplate } = await import('@linearbits/label-templates');
const { instantiateTemplate } = await import('../../templates/instantiate');
const { makeLabelSize } = await import('../../catalog/sizes');

function render(brandColors?: ProjectState['settings']['brandColors']): string {
  const base = useProjectStore.getState();
  hoisted.state = { ...base, settings: { ...base.settings, brandColors } };
  return renderToStaticMarkup(createElement(BrandKitPanel, { target: null }));
}

function palette(html: string): string {
  const start = html.indexOf('class="brand-kit__swatches"');
  return html.slice(start, html.indexOf('class="brand-kit__checks"', start));
}

beforeEach(() => {
  useProjectStore.getState().loadDoc(emptyDoc('Brand kit test'));
});

describe('BrandKitPanel colours', () => {
  it("edits each campaign colour with the inspector's colour field", () => {
    const html = palette(render({ primary: '#0b57d0', secondary: '#172033', accent: '#e11d48' }));
    expect(html.match(/class="field color-field"/g)).toHaveLength(3);
    for (const [label, hex] of [
      ['Primary', '0B57D0'],
      ['Ink', '172033'],
      ['Offer', 'E11D48'],
    ]) {
      expect(html).toContain(`aria-label="${label} hex value"`);
      expect(html).toContain(`value="${hex}"`);
      expect(html).toContain(`aria-label="${label}: open colour picker"`);
    }
    // No quick swatches: the kit is where those colours come from.
    expect(html).not.toContain('color-field__swatches');
    expect(html).not.toContain('brand-kit__hex');
    expect(html).not.toContain('brand-kit__chip');
  });

  it('keeps the colour preview in the collapsed summary', () => {
    const html = render({
      primary: '#0b57d0',
      secondary: '#172033',
      accent: '#e11d48',
    });
    expect(html).toContain(
      '<span class="brand-kit__stack" aria-hidden="true"><i style="background:#0b57d0"></i><i style="background:#172033"></i><i style="background:#e11d48"></i></span>',
    );
  });

  it('starts from the stock palette', () => {
    const html = palette(render());
    expect(html).toContain('value="0B57D0"');
    expect(html).toContain('value="EF4444"');
  });

  it('gives the icon controls the shared tooltip', () => {
    const base = useProjectStore.getState();
    hoisted.state = {
      ...base,
      settings: { ...base.settings, storeLogo: 'data:image/png;base64,AAAA' },
    };
    const html = renderToStaticMarkup(createElement(BrandKitPanel, { target: null }));
    expect(html).toMatch(
      /aria-label="Remove store logo"(?: tabindex="0")? data-tip="Remove store logo"/,
    );
    expect(html).toMatch(
      /aria-label="Primary: open colour picker"(?: tabindex="0")? data-tip="Open colour picker"/,
    );
    expect(html).not.toMatch(/<(input|button)[^>]*class="brand-kit__icon-button"[^>]*title=/);
    expect(html).not.toMatch(/<input[^>]*type="color"[^>]*title=/);
  });
});

type ButtonProps = {
  children?: ReactNode | undefined;
  onClick?: (() => void) | undefined;
  type?: string | undefined;
  onChange?:
    | ((event: { target: { files: Array<Partial<File>>; value: string } }) => void)
    | undefined;
};

function textOf(node: ReactNode): string {
  if (Array.isArray(node)) return node.map(textOf).join('');
  if (typeof node === 'string' || typeof node === 'number') return `${node}`;
  return isValidElement<ButtonProps>(node) ? textOf(node.props.children) : '';
}

function findElement(
  node: ReactNode,
  matches: (element: ReactElement<ButtonProps>) => boolean,
): ReactElement<ButtonProps> | null {
  if (Array.isArray(node)) {
    for (const child of node) {
      const found = findElement(child, matches);
      if (found) return found;
    }
    return null;
  }
  if (!isValidElement<ButtonProps>(node)) return null;
  if (matches(node)) return node;
  return findElement(node.props.children, matches);
}

function findButton(node: ReactNode, label: string): ReactElement<ButtonProps> | null {
  return findElement(
    node,
    (element) => element.type === 'button' && textOf(element.props.children).trim() === label,
  );
}

describe('BrandKitPanel logo upload', () => {
  it('calls a logo that is too big a logo', () => {
    hoisted.state = useProjectStore.getState();
    let pass = 0;
    const Probe = () => {
      const panel = BrandKitPanel({ target: null });
      if (pass === 0) {
        const input = findElement(
          panel,
          (element) => element.type === 'input' && element.props.type === 'file',
        );
        input!.props.onChange!({
          target: {
            files: [{ name: 'logo.png', type: 'image/png', size: 26 * 1024 * 1024 }],
            value: 'C:\\fakepath\\logo.png',
          },
        });
      }
      pass += 1;
      return panel;
    };
    const html = renderToStaticMarkup(createElement(Probe));
    expect(pass).toBe(2);
    expect(html).toContain('That logo is over 25 MB — export a smaller copy first.');
    expect(html).not.toContain('That photo');
  });
});

describe('BrandKitPanel Apply colours', () => {
  it("recolours a red promo's backdrop in one undoable step", () => {
    const store = useProjectStore.getState();
    const template = getTemplate('promo-discount-smile');
    const data = instantiateTemplate({
      template,
      themeId: 'red',
      size: makeLabelSize(template.defaultSizeId),
    });
    const nodeId = store.addLabel(data);
    const kit = { primary: '#0f766e', secondary: '#172033', accent: '#7c3aed' };
    store.setSettings({ brandColors: kit });
    const state = useProjectStore.getState();
    const target = state.nodes.find((node) => node.id === nodeId)!;
    hoisted.state = state;
    let panel: ReactNode = null;
    const Probe = () => {
      panel = BrandKitPanel({ target });
      return null;
    };
    renderToStaticMarkup(createElement(Probe));
    const apply = findButton(panel, 'Apply colours');
    expect(apply).not.toBeNull();

    const depth = useProjectStore.getState().past.length;
    apply!.props.onClick!();
    const background = () =>
      useProjectStore.getState().nodes.find((node) => node.id === nodeId)!.data.background;
    expect(background().fill).toBe(kit.primary);
    expect(background().gradient?.from).toBe(kit.primary);
    expect(useProjectStore.getState().past).toHaveLength(depth + 1);

    useProjectStore.getState().undo();
    expect(background()).toEqual(data.background);
  });
});
