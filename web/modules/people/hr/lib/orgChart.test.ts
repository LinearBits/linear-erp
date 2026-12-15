import { describe, expect, it } from 'vitest';
import {
  departmentForest,
  flattenForest,
  layoutOrgForest,
  NO_DEPARTMENT_ID,
  ORG_LAYOUT,
  orgNodeLabel,
  pathTo,
  reportingForest,
  searchOrg,
} from './orgChart';
import type { DepartmentRow, Person } from './people';

function person(id: string, managerId = '', departmentId = ''): Person {
  return {
    id,
    name: id,
    title: '',
    departmentId,
    managerId,
    status: 'active',
    hireDate: null,
    email: '',
  };
}

function overlaps(a: { x: number; y: number }, b: { x: number; y: number }): boolean {
  return Math.abs(a.x - b.x) < ORG_LAYOUT.width && Math.abs(a.y - b.y) < ORG_LAYOUT.height;
}

describe('org chart', () => {
  it('nests people under their managers and survives loops and missing managers', () => {
    const forest = reportingForest([
      person('ceo'),
      person('cto', 'ceo'),
      person('dev', 'cto'),
      person('orphan', 'nobody'),
      person('loop-a', 'loop-b'),
      person('loop-b', 'loop-a'),
    ]);
    const ids = flattenForest(forest).map((n) => n.id);
    expect(ids.sort()).toEqual(['ceo', 'cto', 'dev', 'loop-a', 'loop-b', 'orphan']);
    expect(forest[0]?.id).toBe('ceo');
    expect(pathTo(forest, 'dev')).toEqual(['ceo', 'cto', 'dev']);
    expect(pathTo(forest, 'missing')).toEqual([]);
  });

  it('groups staff under departments, manager first, with an unassigned bucket', () => {
    const departments: DepartmentRow[] = [
      { id: 'hq', name: 'HQ', parentId: '', managerId: '', active: true },
      { id: 'ops', name: 'Ops', parentId: 'hq', managerId: 'zed', active: true },
      { id: 'old', name: 'Old', parentId: '', managerId: '', active: false },
    ];
    const forest = departmentForest(
      [person('amy', '', 'ops'), person('zed', '', 'ops'), person('lone')],
      departments,
    );
    expect(forest.map((n) => n.id)).toEqual(['dept:hq', NO_DEPARTMENT_ID]);
    const ops = forest[0]?.children.find((n) => n.id === 'dept:ops');
    expect(ops?.headcount).toBe(2);
    expect(ops?.children.map((n) => n.id)).toEqual(['zed', 'amy']);
  });

  it('lays out every node once without overlaps and links each child to its parent', () => {
    const people = [person('ceo')];
    for (let i = 0; i < 12; i += 1) people.push(person(`r${i}`, 'ceo'));
    people.push(person('lead'), person('a', 'lead'), person('b', 'a'), person('c', 'a'));
    people.push(person('solo1'), person('solo2'));
    const forest = reportingForest(people);
    const layout = layoutOrgForest(forest);
    expect(layout.nodes).toHaveLength(people.length);
    expect(new Set(layout.nodes.map((n) => n.id)).size).toBe(people.length);
    for (let i = 0; i < layout.nodes.length; i += 1) {
      for (let j = i + 1; j < layout.nodes.length; j += 1) {
        expect(overlaps(layout.nodes[i]!, layout.nodes[j]!)).toBe(false);
      }
    }
    // Every person with a manager has exactly one edge in.
    expect(layout.edges).toHaveLength(people.filter((p) => p.managerId).length);
    expect(layout.edges.filter((e) => e.source === 'ceo').every((e) => e.stacked)).toBe(true);
    expect(layout.width).toBeGreaterThan(0);
    expect(layout.height).toBeGreaterThan(0);
  });

  it('lays out an empty forest as nothing', () => {
    expect(layoutOrgForest([])).toEqual({ nodes: [], edges: [], width: 0, height: 0 });
  });

  it('finds people by name, title or email and departments by name', () => {
    const lead = {
      ...person('lead'),
      name: 'Amira Haddad',
      title: 'Head of Ops',
      email: 'amira@x.io',
    };
    const forest = departmentForest(
      [lead, { ...person('b', 'lead', 'ops'), name: 'Bo' }],
      [{ id: 'ops', name: 'Ops team', parentId: '', managerId: 'lead', active: true }],
    );
    const flat = flattenForest(forest);
    expect(searchOrg(flat, '  OPS ').map(orgNodeLabel)).toEqual(['Ops team', 'Amira Haddad']);
    expect(searchOrg(flat, 'amira@').map((n) => n.id)).toEqual(['lead']);
    expect(searchOrg(flat, '   ')).toEqual([]);
  });
});
