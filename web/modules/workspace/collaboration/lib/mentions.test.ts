import { describe, expect, it } from 'vitest';
import {
  insertMention,
  memberOptions,
  mentionQueryAt,
  mentionsIn,
  readMentions,
  splitMentions,
} from './mentions';

describe('mentionQueryAt', () => {
  it('finds the @query being typed at the caret', () => {
    expect(mentionQueryAt('@', 1)).toEqual({ start: 0, query: '' });
    expect(mentionQueryAt('Hi @om', 6)).toEqual({ start: 3, query: 'om' });
    expect(mentionQueryAt('Done.\n(@نا', 10)).toEqual({ start: 7, query: 'نا' });
    expect(mentionQueryAt('Hi @om and more', 6)).toEqual({ start: 3, query: 'om' });
  });

  it('ignores an @ inside a word or an address, and a finished mention', () => {
    expect(mentionQueryAt('mail omar@example', 17)).toBeNull();
    expect(mentionQueryAt('Hi @Omar Said ', 14)).toBeNull();
    expect(mentionQueryAt('Hi @om', 2)).toBeNull();
  });
});

describe('insertMention', () => {
  it('replaces the query with the name and a space, caret after it', () => {
    expect(insertMention('Hi @om', 3, 6, 'Omar Said')).toEqual({
      text: 'Hi @Omar Said ',
      caret: 14,
    });
    expect(insertMention('Hi @om please', 3, 6, 'Omar Said')).toEqual({
      text: 'Hi @Omar Said please',
      caret: 14,
    });
  });
});

describe('mentions', () => {
  const omar = { user_id: 'u2', name: 'Omar Said' };
  const nadia = { user_id: 'u3', name: 'Nadia' };

  it('keeps the mentions still in the text, once per person', () => {
    expect(mentionsIn('Thanks @Omar Said', [omar, nadia, omar])).toEqual([omar]);
  });

  it('reads stored mentions as a list or its JSON', () => {
    expect(
      readMentions(
        '[{"user_id":"u2","name":" Omar  Said "},{"id":"u3","name":"Nadia"},{"user_id":"u2","name":"x"},{"name":"No id"}]',
      ),
    ).toEqual([omar, nadia]);
    expect(readMentions(null)).toEqual([]);
    expect(readMentions('not json')).toEqual([]);
  });

  it('splits the text so mentions can be drawn apart, the longest name first', () => {
    const omarAlone = { user_id: 'u9', name: 'Omar' };
    expect(splitMentions('Hi @Omar Said and @Omar, see @Nobody', [omarAlone, omar])).toEqual([
      { text: 'Hi ' },
      { text: '@Omar Said', mention: omar },
      { text: ' and ' },
      { text: '@Omar', mention: omarAlone },
      { text: ', see @Nobody' },
    ]);
    expect(splitMentions('No one (a+b)', [{ user_id: 'u4', name: 'a+b' }])).toEqual([
      { text: 'No one (a+b)' },
    ]);
  });
});

describe('memberOptions', () => {
  it('offers the members found, without the writer, up to the limit', () => {
    const members = [
      { id: 'u1', name: 'Amira Hassan', email: '' },
      { id: 'u2', name: 'Omar Said', email: 'omar@example.com' },
      { id: 'u3', name: 'Nadia Farouk', email: '' },
    ];
    expect(memberOptions(members, 'u1')).toEqual(members.slice(1));
    expect(memberOptions(members, 'u9', 2)).toEqual(members.slice(0, 2));
    expect(memberOptions(members, 'u1', 1)).toEqual([members[1]]);
  });
});
