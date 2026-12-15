import { describe, expect, it } from 'vitest';
import { SAMPLE_GROUPS, fieldToken, insertAt, templateProblems } from './sampleData';

describe('template data check', () => {
  it('accepts the standard pieces', () => {
    const ok = `
      {{> document_styles}}
      <h1>{{company.name}}</h1>{{!-- a note --}}
      <p>{{document.title}} {{document.number}} · {{formatDate document.date "long"}}</p>
      {{#each lines}}<td>{{lineNumber @index}} {{name}} {{formatCurrency amount ../document.currency}}</td>{{/each}}
      {{#if document.amount_paid}}paid{{else}}open{{/if}}
      {{{party.address}}}`;
    expect(templateProblems(ok)).toEqual([]);
  });

  it('accepts the fields real documents carry beyond the sample', () => {
    expect(
      templateProblems(
        '{{document.reference}} {{document.terms}} {{document.footer}} {{party.phone}} {{party.tax_id}}',
      ),
    ).toEqual([]);
  });

  it('accepts the company fields the built-in header and footer use', () => {
    expect(
      templateProblems(
        '<img src="{{company.logo_url}}"> {{company.registration_number}} {{company.website}} {{company.country}}',
      ),
    ).toEqual([]);
  });

  it('flags misspelt fields, unknown roots and missing partials once each', () => {
    const problems = templateProblems(
      '{{document.totl}} {{customer.name}} {{document.totl}} {{> footer_note}} {{> my_header}} {{totl}}',
      ['my_header'],
    );
    expect(problems.map((p) => p.token)).toEqual([
      '{{document.totl}}',
      '{{customer.name}}',
      '{{> footer_note}}',
      '{{totl}}',
    ]);
  });

  it('inserts tokens for fields and line fields', () => {
    const doc = SAMPLE_GROUPS.find((g) => g.root === 'document')!;
    const lines = SAMPLE_GROUPS.find((g) => g.root === 'lines')!;
    expect(fieldToken(doc, doc.fields[0]!)).toBe('{{document.title}}');
    expect(fieldToken(lines, lines.fields[0]!)).toBe('{{name}}');
    expect(insertAt('ab', 1, 1, 'X')).toEqual({ text: 'aXb', caret: 2 });
    expect(insertAt('abcd', 1, 3, '-')).toEqual({ text: 'a-d', caret: 2 });
  });
});
