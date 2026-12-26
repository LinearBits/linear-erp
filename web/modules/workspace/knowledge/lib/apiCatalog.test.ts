import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import {
  API_ENTITIES,
  API_FUNCTIONS,
  API_READ_ONLY_ENTITIES,
  API_READ_ONLY_FUNCTIONS,
  API_ROUTES,
} from './apiCatalog';
import { apiAreas, entityEndpoints, functionEndpoint } from './apiDocs';

const docs = new URL('../../../../../backend/docs/', import.meta.url);
const routes = JSON.parse(readFileSync(new URL('routes.json', docs), 'utf8')) as {
  method: string;
  pattern: string;
}[];
const meta = JSON.parse(readFileSync(new URL('openapi-metadata.json', docs), 'utf8')) as Record<
  string,
  string[]
>;

describe('API catalog mirror', () => {
  it('lists every tenant /api/v1 route the backend serves', () => {
    const expected = [
      ...new Set(
        routes
          .filter(
            (r) => r.pattern.startsWith('/api/v1/') && !r.pattern.startsWith('/api/v1/platform/'),
          )
          .map((r) => `${r.method} ${r.pattern}`),
      ),
    ].sort((a, b) => {
      const [ma, pa] = a.split(' ') as [string, string];
      const [mb, pb] = b.split(' ') as [string, string];
      return pa === pb ? ma.localeCompare(mb) : pa < pb ? -1 : 1;
    });
    expect(API_ROUTES.map(([m, p]) => `${m} ${p}`)).toEqual(expected);
  });

  it('lists the entities and functions in the OpenAPI metadata', () => {
    expect(API_ENTITIES).toEqual([...(meta['entities'] ?? [])].sort());
    expect(API_READ_ONLY_ENTITIES).toEqual([...(meta['read_only_entities'] ?? [])].sort());
    expect(API_FUNCTIONS).toEqual([...(meta['functions'] ?? [])].sort());
    expect(API_READ_ONLY_FUNCTIONS).toEqual([...(meta['read_only_functions'] ?? [])].sort());
  });
});

describe('API docs', () => {
  it('groups routes by area and filters them', () => {
    const areas = apiAreas(API_ROUTES, '');
    const entities = areas.find((a) => a.id === 'entities');
    expect(entities?.title).toBe('Records');
    expect(entities?.routes.some(([m, p]) => m === 'POST' && p.endsWith('/bulk-create'))).toBe(
      true,
    );
    const filtered = apiAreas(API_ROUTES, 'bulk-create');
    expect(filtered.flatMap((a) => a.routes)).toEqual([
      ['POST', '/api/v1/entities/{entityName}/bulk-create'],
    ]);
  });

  it('fills an entity into the generic routes', () => {
    const endpoints = entityEndpoints(API_ROUTES, 'appointment');
    expect(endpoints).toContainEqual(['POST', '/api/v1/entities/appointment/filter']);
    expect(endpoints.every(([, p]) => !p.includes('{entityName}'))).toBe(true);
    expect(functionEndpoint('confirmBooking')).toBe('/api/v1/functions/confirmBooking');
  });
});
