import type { LabelNodeShape, ProjectVariable } from '../types';
import { BINDING_TOKENS, renameToken, usedTokens } from './bindings';

const MAX_VARIABLE_KEY_LENGTH = 32;
export const MAX_VARIABLES = 50;
export const MAX_VARIABLE_VALUE_LENGTH = 500;

const BUILT_IN_BY_LOWER = new Map(
  BINDING_TOKENS.map((token) => [token.id.toLowerCase(), token.id]),
);

/**
 * Why a key can't name a variable, or null when it can. ownKey is the key the
 * variable has now, so a rename may change only its capitals.
 */
export function variableKeyProblem(
  key: string,
  variables: readonly ProjectVariable[] = [],
  ownKey?: string,
): string | null {
  if (key === '') return 'Give the variable a name.';
  if (!/^[A-Za-z]/.test(key)) return 'Start the name with a letter from A to Z.';
  if (/[^A-Za-z0-9_]/.test(key)) return 'Use only A–Z, digits and _, with no spaces.';
  if (key.length > MAX_VARIABLE_KEY_LENGTH)
    return `Keep the name to ${MAX_VARIABLE_KEY_LENGTH} characters or fewer.`;
  const lower = key.toLowerCase();
  const builtIn = BUILT_IN_BY_LOWER.get(lower);
  if (builtIn) return `{${builtIn}} is a built-in field, so pick another name.`;
  const clash = variables.find(
    (variable) => variable.key.toLowerCase() === lower && variable.key !== ownKey,
  );
  if (clash)
    return `There is already a variable called “${clash.key}”; capitals don’t make names different.`;
  return null;
}

export function clampVariableValue(value: string): string {
  if (value.length <= MAX_VARIABLE_VALUE_LENGTH) return value;
  return Array.from(value).slice(0, MAX_VARIABLE_VALUE_LENGTH).join('');
}

function valueOf(raw: unknown): string {
  if (typeof raw === 'string') return clampVariableValue(raw);
  if (typeof raw === 'number' && Number.isFinite(raw)) return String(raw);
  return '';
}

/** Keeps valid, unique, non-built-in keys in order, up to the limit. */
export function normalizeVariables(raw: unknown): ProjectVariable[] | undefined {
  if (!Array.isArray(raw)) return undefined;
  const kept: ProjectVariable[] = [];
  for (const entry of raw) {
    if (kept.length >= MAX_VARIABLES) break;
    if (!entry || typeof entry !== 'object' || Array.isArray(entry)) continue;
    const { key, value } = entry as { key?: unknown; value?: unknown };
    if (typeof key !== 'string' || variableKeyProblem(key, kept) !== null) continue;
    kept.push({ key, value: valueOf(value) });
  }
  return kept.length > 0 ? kept : undefined;
}

/** variable1, variable2… the first one free to use. */
export function nextVariableKey(variables: readonly ProjectVariable[] = []): string {
  for (let index = variables.length + 1; ; index += 1) {
    const key = `variable${index}`;
    if (variableKeyProblem(key, variables) === null) return key;
  }
}

/** How many text elements, hidden ones included, use each variable. */
export function variableUsage(
  nodes: readonly LabelNodeShape[],
  variables: readonly ProjectVariable[] = [],
): Map<string, number> {
  const counts = new Map(variables.map((variable) => [variable.key, 0]));
  if (variables.length === 0) return counts;
  for (const node of nodes) {
    for (const element of node.data.elements) {
      if (element.type !== 'text') continue;
      for (const token of usedTokens(element.content, variables)) {
        const count = counts.get(token);
        if (count !== undefined) counts.set(token, count + 1);
      }
    }
  }
  return counts;
}

/** Nodes with {from} renamed to {to}; untouched nodes keep their identity. */
export function renameVariableInNodes<T extends LabelNodeShape>(
  nodes: readonly T[],
  from: string,
  to: string,
): T[] {
  return nodes.map((node) => {
    let changed = false;
    const elements = node.data.elements.map((element) => {
      if (element.type !== 'text') return element;
      const content = renameToken(element.content, from, to);
      if (content === element.content) return element;
      changed = true;
      return { ...element, content };
    });
    return changed ? { ...node, data: { ...node.data, elements } } : node;
  });
}
