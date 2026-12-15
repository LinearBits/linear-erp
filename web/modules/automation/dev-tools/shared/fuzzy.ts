// Subsequence fuzzy match: every character of `query` must appear in `target`
// in order (not necessarily contiguous). Returns null on no match, otherwise
// a score where lower is a better match (contiguous, early matches score best).
export function fuzzyScore(query: string, target: string): number | null {
  const q = query.trim().toLowerCase();
  if (!q) return 0;
  const t = target.toLowerCase();
  let ti = 0;
  let score = 0;
  let gapPenalty = 0;
  for (let qi = 0; qi < q.length; qi += 1) {
    const found = t.indexOf(q[qi]!, ti);
    if (found === -1) return null;
    gapPenalty += found - ti;
    ti = found + 1;
  }
  score = ti + gapPenalty * 2;
  return score;
}
