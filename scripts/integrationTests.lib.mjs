// The rules of scripts/integration-tests.mjs: which packages run in a shard and
// which skips mean that a test found no database.

export function isDatabaseTestSource(source) {
  return (
    /^\s*\/\/go:build[ \t]+.*\bintegration\b/m.test(source) ||
    /(?:Getenv|LookupEnv)\(\s*"[A-Z_]*DATABASE_URL"\s*\)/.test(source) ||
    /\.(?:Open(?:ReadCommitted)?Integration\w*Pool|RequireIntegrationDB|Integration(?:RLS)?DatabaseURL|IntegrationPoolConfigForDatabase)\s*\(/.test(source)
  );
}

/**
 * Splits packages into `total` shards of about the same number of database test
 * files, and returns shard `index` (1-based). The heaviest package goes first
 * to the lightest shard, so the split is the same on every machine.
 */
export function shardPackages(packages, index, total) {
  const shards = Array.from({ length: total }, () => ({ weight: 0, packages: [] }));
  const heaviestFirst = [...packages].sort(
    (a, b) => b.weight - a.weight || a.importPath.localeCompare(b.importPath),
  );
  for (const pkg of heaviestFirst) {
    const lightest = shards.reduce((best, shard) => (shard.weight < best.weight ? shard : best));
    lightest.weight += pkg.weight;
    lightest.packages.push(pkg.importPath);
  }
  return shards[index - 1].packages.sort();
}

/** Reads `--shard=2/3`; without it the whole suite is one shard. */
export function parseShard(args) {
  const flag = args.find((arg) => arg.startsWith('--shard='));
  if (!flag) return { index: 1, total: 1 };
  const match = /^--shard=(\d+)\/(\d+)$/.exec(flag);
  const index = Number(match?.[1]);
  const total = Number(match?.[2]);
  if (!match || index < 1 || index > total) {
    throw new Error(`--shard must look like 1/3, got ${flag}`);
  }
  return { index, total };
}

const NO_DATABASE = [
  /[A-Z_]*DATABASE_URL\b/,
  /database (is )?(unavailable|unreachable|not (set|configured|reachable))/i,
  /unable to (create|open) (a )?pool/i,
  /cannot create a scratch database/i,
];

/** Whether a skip reason says the test had no database to run on. */
export function isMissingDatabaseSkip(reason) {
  return NO_DATABASE.some((pattern) => pattern.test(reason));
}

/** The message of the t.Skip call: the last `file.go:line:` entry of the test's output. */
export function skipReason(text) {
  const lines = text.split('\n');
  const start = lines.findLastIndex((line) => /^\s+[\w.-]+\.go:\d+: /.test(line));
  if (start < 0) return text.trim();
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((line) => !/^\s{8}/.test(line));
  return [lines[start], ...rest.slice(0, end < 0 ? rest.length : end)].map((line) => line.trim()).join(' ');
}

/** Gathers `go test -json` events into counts, failures and skips. */
export function createCollector() {
  const output = new Map();
  const counts = { pass: 0, fail: 0, skip: 0 };
  const failures = [];
  const skips = [];
  const take = (key) => {
    const text = (output.get(key) ?? []).join('');
    output.delete(key);
    return text;
  };
  return {
    counts,
    failures,
    skips,
    add(event) {
      const key = `${event.Package}\t${event.Test ?? ''}`;
      if (event.Action === 'output') {
        if (!output.has(key)) output.set(key, []);
        output.get(key).push(event.Output);
        return;
      }
      if (!['pass', 'fail', 'skip'].includes(event.Action)) return;
      const text = take(key);
      const name = `${event.Package} ${event.Test ?? ''}`.trim();
      if (event.Test) counts[event.Action] += 1;
      if (event.Action === 'fail') failures.push({ name, text });
      if (event.Action === 'skip' && event.Test) {
        skips.push({ name, reason: skipReason(text) });
      }
    },
  };
}
