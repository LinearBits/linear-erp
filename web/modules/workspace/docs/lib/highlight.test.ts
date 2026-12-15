import { describe, expect, it } from 'vitest';
import { grammarFor, highlightCode } from './highlight';

describe('highlightCode', () => {
  it('maps fence languages to grammars', () => {
    expect(grammarFor('bash')).toBe('shellscript');
    expect(grammarFor('TS')).toBe('typescript');
    expect(grammarFor('mermaid')).toBeUndefined();
    expect(grammarFor('')).toBeUndefined();
  });

  it('returns light and dark colours per token, line by line', async () => {
    const lines = await highlightCode('package main\nfunc main() {}', 'go');
    expect(lines).toHaveLength(2);
    expect(lines?.map((line) => line.map((token) => token.content).join(''))).toEqual([
      'package main',
      'func main() {}',
    ]);
    const keyword = lines?.[0]?.find((token) => token.content.includes('package'));
    expect(keyword?.light).toMatch(/^#/);
    expect(keyword?.dark).toMatch(/^#/);
    expect(keyword?.light).not.toBe(keyword?.dark);
  });

  it('leaves unknown languages plain', async () => {
    expect(await highlightCode('graph TD', 'mermaid')).toBeNull();
  });
});
