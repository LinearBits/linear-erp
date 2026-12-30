import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import {
  API_ENTITIES,
  API_FUNCTIONS,
  API_READ_ONLY_ENTITIES,
  API_READ_ONLY_FUNCTIONS,
  API_ROUTES,
} from './apiCatalog';
import { apiAreas, entityEndpoints, functionEndpoint, listExample } from './apiDocs';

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
    expect(endpoints).toContainEqual(['GET', '/api/v1/entities/appointment/']);
    expect(endpoints).toContainEqual(['POST', '/api/v1/entities/appointment/filter']);
    expect(endpoints.every(([, p]) => !p.includes('{entityName}'))).toBe(true);
    expect(functionEndpoint('confirmBooking')).toBe('/api/v1/functions/confirmBooking');
  });

  it('limits read-only records to the actual read paths', () => {
    const endpoints = entityEndpoints(API_ROUTES, 'auditlog', true);
    expect(endpoints).toContainEqual(['POST', '/api/v1/entities/auditlog/filter']);
    expect(endpoints).toContainEqual(['GET', '/api/v1/entities/auditlog/{id}']);
    expect(endpoints.filter(([method]) => method !== 'GET')).toEqual([
      ['POST', '/api/v1/entities/auditlog/filter'],
      ['POST', '/api/v1/entities/auditlog/list'],
      ['POST', '/api/v1/entities/auditlog/search'],
    ]);
  });

  it('matches the HTTP method and a non-adjacent endpoint segment together', () => {
    const routes = apiAreas(API_ROUTES, 'get entities schema').flatMap((area) => area.routes);
    expect(routes).toEqual([['GET', '/api/v1/entities/{entityName}/schema']]);
  });

  it('builds a paginated filter example without a credential or a write retry key', () => {
    const example = listExample('https://example.test/api/v1', 'customer');
    expect(example).toContain('https://example.test/api/v1/entities/customer/filter');
    expect(example).toContain('LINEARBITS_API_KEY');
    expect(example).not.toContain('Idempotency-Key');
    expect(example).toContain('"response_mode":"paginated"');
  });
});
