import { describe, expect, it, vi } from 'vitest';
import { canReceiveFocus, handBackFocus, isRestoringFocus, restoreFocus } from './useModalDialog';

describe('restoreFocus', () => {
  it('flags the focus it hands back only while focusing', () => {
    const seen: Array<{ restoring: boolean; options?: FocusOptions | undefined }> = [];
    const element = {
      focus(options?: FocusOptions) {
        seen.push({ restoring: isRestoringFocus(), options });
      },
    } as unknown as HTMLElement;

    restoreFocus(element, { preventScroll: true });
    expect(seen).toEqual([{ restoring: true, options: { preventScroll: true } }]);
    expect(isRestoringFocus()).toBe(false);

    restoreFocus(null);
    restoreFocus(undefined);
    expect(seen).toHaveLength(1);
  });

  it('clears the flag when focusing throws', () => {
    const element = {
      focus() {
        throw new Error('detached');
      },
    } as unknown as HTMLElement;

    expect(() => restoreFocus(element)).toThrow('detached');
    expect(isRestoringFocus()).toBe(false);
  });
});

/**
 * A page whose elements take focus only while `connected`; `resting` marks
 * the body and the route container, where focus sits when no control has it.
 */
function fakePage() {
  const doc = { activeElement: null as unknown };
  const make = (name: string, { connected = true, resting = false } = {}) => {
    const element = {
      name,
      connected,
      ownerDocument: doc,
      matches: () => resting,
      focus: vi.fn(() => {
        if (element.connected) doc.activeElement = element;
      }),
    };
    return element;
  };
  const body = make('body', { resting: true });
  const route = make('app route', { resting: true });
  doc.activeElement = body;
  return { doc, body, route, make };
}

const asElement = (value: unknown) => value as HTMLElement;

describe('handBackFocus', () => {
  it('returns focus to the control that had it, leaving the fallback unused', () => {
    const { doc, make } = fakePage();
    const previous = make('canvas element');
    const fallback = vi.fn(() => asElement(make('quick actions')));

    handBackFocus(asElement(previous), fallback);

    expect(doc.activeElement).toBe(previous);
    expect(fallback).not.toHaveBeenCalled();
  });

  it('hands focus to the fallback when it rested on the body or the page', () => {
    const { doc, body, route, make } = fakePage();
    const importButton = make('import');

    handBackFocus(asElement(body), () => asElement(importButton));
    expect(doc.activeElement).toBe(importButton);
    expect(body.focus).not.toHaveBeenCalled();

    doc.activeElement = body;
    handBackFocus(asElement(route), () => asElement(importButton));
    expect(doc.activeElement).toBe(importButton);
    expect(route.focus).not.toHaveBeenCalled();
  });

  it('hands focus to the fallback when the control is gone or nothing had focus', () => {
    const { doc, make } = fakePage();
    const gone = make('removed row', { connected: false });
    const button = make('quick actions');

    handBackFocus(asElement(gone), () => asElement(button));
    expect(gone.focus).toHaveBeenCalledOnce();
    expect(doc.activeElement).toBe(button);

    const other = make('export');
    handBackFocus(null, () => asElement(other));
    expect(doc.activeElement).toBe(other);
  });

  it("marks the fallback's focus as handed back, not moved by the user", () => {
    const { body, make } = fakePage();
    const button = make('export');
    let restoring = false;
    button.focus.mockImplementation(() => {
      restoring = isRestoringFocus();
    });

    handBackFocus(asElement(body), () => asElement(button));

    expect(restoring).toBe(true);
  });

  it('keeps the old behaviour without a fallback, or when it finds nothing', () => {
    const { doc, route, make } = fakePage();

    handBackFocus(asElement(route));
    expect(doc.activeElement).toBe(route);

    const gone = make('removed row', { connected: false });
    handBackFocus(asElement(gone), () => null);
    expect(doc.activeElement).toBe(route);

    const button = make('undo');
    handBackFocus(asElement(button));
    expect(doc.activeElement).toBe(button);

    handBackFocus(asElement(route), () => null);
    expect(doc.activeElement).toBe(route);
  });
});

describe('canReceiveFocus', () => {
  const element = ({ rendered = true, disabled = false, hiddenAncestor = false } = {}) =>
    ({
      offsetParent: rendered ? {} : null,
      matches: (selector: string) => selector === ':disabled' && disabled,
      closest: (selector: string) =>
        selector === '[aria-hidden="true"]' && hiddenAncestor ? {} : null,
    }) as unknown as HTMLElement;

  it('accepts a rendered, enabled control', () => {
    expect(canReceiveFocus(element())).toBe(true);
  });

  it('refuses hidden, disabled and aria-hidden controls', () => {
    expect(canReceiveFocus(element({ rendered: false }))).toBe(false);
    expect(canReceiveFocus(element({ disabled: true }))).toBe(false);
    expect(canReceiveFocus(element({ hiddenAncestor: true }))).toBe(false);
  });
});
