import type { HighlighterCore, LanguageRegistration } from 'shiki/core';

export interface CodeToken {
  readonly content: string;
  readonly light: string | undefined;
  readonly dark: string | undefined;
  readonly italic: boolean;
  readonly bold: boolean;
}

type LangModule = { readonly default: readonly LanguageRegistration[] };

const GRAMMARS: Readonly<Record<string, () => Promise<LangModule>>> = {
  shellscript: () => import('@shikijs/langs/shellscript'),
  go: () => import('@shikijs/langs/go'),
  javascript: () => import('@shikijs/langs/javascript'),
  typescript: () => import('@shikijs/langs/typescript'),
  jsx: () => import('@shikijs/langs/jsx'),
  tsx: () => import('@shikijs/langs/tsx'),
  json: () => import('@shikijs/langs/json'),
  python: () => import('@shikijs/langs/python'),
  sql: () => import('@shikijs/langs/sql'),
  yaml: () => import('@shikijs/langs/yaml'),
  toml: () => import('@shikijs/langs/toml'),
  css: () => import('@shikijs/langs/css'),
  diff: () => import('@shikijs/langs/diff'),
};

const ALIASES: Readonly<Record<string, string>> = {
  bash: 'shellscript',
  sh: 'shellscript',
  shell: 'shellscript',
  zsh: 'shellscript',
  console: 'shellscript',
  golang: 'go',
  js: 'javascript',
  mjs: 'javascript',
  cjs: 'javascript',
  ts: 'typescript',
  mts: 'typescript',
  py: 'python',
  yml: 'yaml',
  jsonc: 'json',
};

/** The shiki grammar for a fence's language, or undefined for plain text. */
export function grammarFor(lang: string): string | undefined {
  const key = lang.toLowerCase();
  const name = ALIASES[key] ?? key;
  return name in GRAMMARS ? name : undefined;
}

let highlighter: Promise<HighlighterCore> | null = null;
const loaded = new Map<string, Promise<void>>();

function getHighlighter(): Promise<HighlighterCore> {
  if (!highlighter) {
    highlighter = (async () => {
      const [{ createHighlighterCore }, { createJavaScriptRegexEngine }, light, dark] =
        await Promise.all([
          import('shiki/core'),
          import('shiki/engine/javascript'),
          import('@shikijs/themes/github-light'),
          import('@shikijs/themes/github-dark'),
        ]);
      return createHighlighterCore({
        themes: [light.default, dark.default],
        langs: [],
        engine: createJavaScriptRegexEngine(),
      });
    })();
    highlighter.catch(() => {
      highlighter = null;
    });
  }
  return highlighter;
}

/**
 * Highlights `code` into lines of tokens carrying both theme colours (GitHub
 * light and dark), loading shiki and the grammar on first use. Resolves to
 * null for a language without a grammar.
 */
export async function highlightCode(code: string, lang: string): Promise<CodeToken[][] | null> {
  const name = grammarFor(lang);
  const load = name ? GRAMMARS[name] : undefined;
  if (!name || !load) return null;
  const core = await getHighlighter();
  let ready = loaded.get(name);
  if (!ready) {
    ready = load().then((mod) => core.loadLanguage(...mod.default));
    ready.catch(() => loaded.delete(name));
    loaded.set(name, ready);
  }
  await ready;
  const lines = core.codeToTokensWithThemes(code, {
    lang: name,
    themes: { light: 'github-light', dark: 'github-dark' },
  });
  return lines.map((line) =>
    line.map((token) => {
      const light = token.variants.light;
      const dark = token.variants.dark;
      const style = light?.fontStyle ?? 0;
      return {
        content: token.content,
        light: light?.color,
        dark: dark?.color,
        italic: (style & 1) !== 0,
        bold: (style & 2) !== 0,
      };
    }),
  );
}
