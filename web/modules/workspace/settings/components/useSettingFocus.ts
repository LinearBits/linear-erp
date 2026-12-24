import { useEffect } from 'react';
import { useLocation } from 'react-router-dom';
import { listFocusables } from '@linearbits/shared/ui/focusable';
import { useExpandSection } from '@erp/components/PageKit';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { sectionsHolding } from '../lib/settingsSearch';
import { useVisibleSettings } from './SettingsFinder';

const WAIT_MS = 6000;
const STEP_MS = 150;
const FLASH_MS = 2200;

function norm(value: string): string {
  return value.replace(/\s+/g, ' ').trim().toLowerCase();
}

/** The smallest element whose own text names the setting (a label, a panel title), outside the summary tiles. */
function findLabel(root: HTMLElement, label: string): HTMLElement | null {
  const want = norm(label);
  let best: HTMLElement | null = null;
  for (const el of root.querySelectorAll<HTMLElement>('label, span, legend, h2, h3, dt, p')) {
    if (el.closest('.erp-kpis')) continue;
    const text = norm(el.textContent ?? '');
    if (text !== want && !(text.startsWith(want) && text.length <= want.length + 14)) continue;
    if (!best || best.contains(el)) best = el;
  }
  return best;
}

/** The first control a member can reach inside `scope`, by the shared focusable policy. */
function firstControl(scope: Element | null): HTMLElement | null {
  return scope instanceof HTMLElement ? (listFocusables(scope)[0] ?? null) : null;
}

function controlNear(el: HTMLElement): HTMLElement | null {
  const label = el.closest('label');
  if (label) {
    const bound = (label as HTMLLabelElement).control;
    return (bound as HTMLElement | null) ?? firstControl(label);
  }
  const panel = el.closest('.erp-panel');
  if (panel && el.closest('header')) {
    for (const part of panel.children) {
      if (part.tagName === 'HEADER') continue;
      const control = firstControl(part);
      if (control) return control;
    }
    return null;
  }
  // A switch row keeps its label and its control in sibling boxes.
  return firstControl(el.parentElement) ?? firstControl(el.closest('.settings-row'));
}

function flash(el: HTMLElement) {
  const previous = {
    outline: el.style.outline,
    offset: el.style.outlineOffset,
    radius: el.style.borderRadius,
  };
  el.style.outline = '2px solid var(--eh, var(--accent))';
  el.style.outlineOffset = '3px';
  el.style.borderRadius = 'var(--radius)';
  window.setTimeout(() => {
    el.style.outline = previous.outline;
    el.style.outlineOffset = previous.offset;
    el.style.borderRadius = previous.radius;
  }, FLASH_MS);
}

/**
 * `?find=<label>` (the settings index's links): opens the section that holds
 * the setting, and once the page has drawn it, scrolls to it, focuses its
 * control and outlines it briefly, then drops the parameter so a reload does
 * not jump again. Gives up quietly when the setting never appears (a panel
 * the viewer cannot see).
 */
export function useSettingFocus(): void {
  const [find, setFind] = useQueryParam('find', '');
  const { pathname } = useLocation();
  const entries = useVisibleSettings();
  const expandSection = useExpandSection();
  useEffect(() => {
    if (!find) return undefined;
    for (const id of sectionsHolding(entries, find, pathname)) expandSection(id);
    const started = Date.now();
    const timer = window.setInterval(() => {
      const root = document.querySelector<HTMLElement>('.erp-page__body');
      const hit = root ? findLabel(root, find) : null;
      if (!hit && Date.now() - started < WAIT_MS) return;
      window.clearInterval(timer);
      setFind(null);
      if (!hit) return;
      const box =
        hit.closest<HTMLElement>('.settings-row') ??
        hit.closest<HTMLElement>('label, .shared-field, .erp-panel') ??
        hit;
      const still = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
      box.scrollIntoView({ block: 'center', behavior: still ? 'auto' : 'smooth' });
      flash(box);
      const control = controlNear(hit);
      control?.focus({ preventScroll: true });
    }, STEP_MS);
    return () => window.clearInterval(timer);
  }, [find, pathname, entries, expandSection, setFind]);
}
