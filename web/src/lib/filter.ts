// matches is true when every word of the query is somewhere in the texts.
export function matches(query: string, ...texts: string[]): boolean {
  const all = texts.join("\n").toLowerCase();
  return query
    .toLowerCase()
    .split(/\s+/)
    .every((w) => all.includes(w));
}
