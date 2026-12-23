import { resourceLabel } from './permissionAreas';

/** The scopes that cover several kinds of record at once (`apikeys/types/scopes.go`). */
export const API_KEY_SETS: readonly { readonly value: string; readonly label: string }[] = [
  { value: 'read:sales', label: 'Read sales' },
  { value: 'write:sales', label: 'Record sales' },
  { value: 'read:inventory', label: 'Read stock' },
  { value: 'write:inventory', label: 'Change stock' },
  { value: 'read:finance', label: 'Read finance' },
  { value: 'write:finance', label: 'Post to finance' },
  { value: 'read:reports', label: 'Read reports' },
];

/** One scope, and why the caller may not put it on a key. */
export interface KeyScope {
  readonly scope: string;
  readonly refused?: string;
}

/** One kind of record a key can be given on its own. */
export interface KeyArea {
  readonly resource: string;
  readonly group: string;
  readonly read: KeyScope;
  readonly write?: KeyScope;
  readonly creates: boolean;
  readonly edits: boolean;
}

/** What a key can be given (`GET …/api-keys/scopes`). */
export interface KeyScopes {
  readonly areas: readonly KeyArea[];
  /** What the server allows one key, 0 for no limit. */
  readonly requests_a_minute: number;
}

/** What a new key may do with one kind of record. */
export type KeyAccess = 'read' | 'write';
export type KeyAreaChoice = Readonly<Record<string, KeyAccess>>;

/** The areas the caller may give, by group, each group by label. */
export function offeredAreas(
  areas: readonly KeyArea[],
): readonly { readonly group: string; readonly areas: readonly KeyArea[] }[] {
  const groups = new Map<string, KeyArea[]>();
  for (const area of areas) {
    if (area.read.refused) continue;
    groups.set(area.group, [...(groups.get(area.group) ?? []), area]);
  }
  return [...groups].map(([group, list]) => ({
    group,
    areas: list.toSorted((a, b) =>
      resourceLabel(a.resource).localeCompare(resourceLabel(b.resource)),
    ),
  }));
}

export function canWrite(area: KeyArea | undefined): boolean {
  return Boolean(area?.write && !area.write.refused);
}

/** What writing means for an area: a key never deletes or approves. */
export function writeLabel(area: KeyArea | undefined): string {
  return area?.edits ? 'Read, add and change' : 'Read and add';
}

export function areaScopes(choice: KeyAreaChoice): string[] {
  return Object.entries(choice).flatMap(([resource, access]) =>
    access === 'write' ? [`read:${resource}`, `write:${resource}`] : [`read:${resource}`],
  );
}

const lowerFirst = (label: string) =>
  /^[A-Z][a-z]/.test(label) ? label.charAt(0).toLowerCase() + label.slice(1) : label;

/** What a key's scopes allow, in words, with an area's reading and writing as one. */
export function scopeLabels(scopes: readonly string[]): string[] {
  const sets = API_KEY_SETS.filter((s) => scopes.includes(s.value)).map((s) => s.label);
  const areas = new Map<string, string[]>();
  for (const scope of scopes) {
    if (API_KEY_SETS.some((s) => s.value === scope)) continue;
    const [verb = '', resource = ''] = scope.split(':');
    areas.set(resource, [...(areas.get(resource) ?? []), verb]);
  }
  return [
    ...sets,
    ...[...areas].map(([resource, verbs]) => {
      const verb = verbs.includes('write')
        ? verbs.includes('read')
          ? 'Read and write'
          : 'Write'
        : 'Read';
      return `${verb} ${lowerFirst(resourceLabel(resource))}`;
    }),
  ];
}
