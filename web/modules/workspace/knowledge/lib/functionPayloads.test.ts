import { readdirSync, readFileSync } from 'node:fs';
import { join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';
import ts from 'typescript';
import { expect, it } from 'vitest';

const web = fileURLToPath(new URL('../../../../', import.meta.url));
const accepted = (
  JSON.parse(readFileSync(join(web, '../backend/docs/openapi-metadata.json'), 'utf8')) as {
    function_fields: Record<string, string[]>;
  }
).function_fields;

const CALLS = new Set(['callErpFunction', 'callErpPlatformFunction', 'runErpFunction']);

/** The fields an object literal is sure to name; a spread adds those of an object it spells out. */
function namedFields(node: ts.Expression): string[] {
  if (ts.isParenthesizedExpression(node)) return namedFields(node.expression);
  if (ts.isConditionalExpression(node)) {
    return [...namedFields(node.whenTrue), ...namedFields(node.whenFalse)];
  }
  if (!ts.isObjectLiteralExpression(node)) return [];
  return node.properties.flatMap((p) => {
    if (ts.isSpreadAssignment(p)) return namedFields(p.expression);
    return p.name && (ts.isIdentifier(p.name) || ts.isStringLiteral(p.name)) ? [p.name.text] : [];
  });
}

function functionNames(node: ts.Expression | undefined): string[] {
  if (!node) return [];
  if (ts.isStringLiteral(node)) return [node.text];
  return ts.isConditionalExpression(node)
    ? [...functionNames(node.whenTrue), ...functionNames(node.whenFalse)]
    : [];
}

// The server refuses a function call that carries a field it does not know, so
// one wrong name breaks the whole screen, and a test with a stand-in server
// cannot see it.
it('sends no function a field it refuses', () => {
  const files = readdirSync(web, { recursive: true, encoding: 'utf8' }).filter(
    (f) => /\.tsx?$/.test(f) && !/\.test\.tsx?$/.test(f) && !f.includes('node_modules'),
  );
  const refused: string[] = [];
  let checked = 0;
  for (const file of files) {
    const text = readFileSync(join(web, file), 'utf8');
    if (![...CALLS].some((name) => text.includes(name))) continue;
    const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true);
    const visit = (node: ts.Node): void => {
      if (ts.isCallExpression(node) && ts.isIdentifier(node.expression)) {
        const payload = node.arguments[1];
        if (CALLS.has(node.expression.text) && payload) {
          for (const name of functionNames(node.arguments[0])) {
            const fields = accepted[name];
            if (!fields) continue;
            checked += 1;
            for (const field of namedFields(payload)) {
              if (!fields.includes(field))
                refused.push(`${relative('.', file)}: ${name} takes no ${field}`);
            }
          }
        }
      }
      ts.forEachChild(node, visit);
    };
    visit(source);
  }
  expect(checked).toBeGreaterThan(300);
  expect(refused).toEqual([]);
});
