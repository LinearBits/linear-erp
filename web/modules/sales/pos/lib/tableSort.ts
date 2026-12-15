/** Every sort value for `keys`: each key ascending and, with a leading `-`, descending. */
export function sortValues(keys: readonly string[]): readonly string[] {
  return keys.flatMap((key) => [key, `-${key}`]);
}
