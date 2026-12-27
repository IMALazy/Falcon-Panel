// Which commands this browser sent to a server, and how often. Only their
// names are kept: the rest may hold something private.
const key = (id: string) => `falcon.commands.${id}`;

export function recall(id: string): Record<string, number> {
  try {
    return JSON.parse(localStorage.getItem(key(id)) ?? "") ?? {};
  } catch {
    return {};
  }
}

export function remember(id: string, command: string) {
  const all = recall(id);
  const name = command.split(" ")[0];
  all[name] = (all[name] ?? 0) + 1;
  const top = Object.entries(all).sort((a, b) => b[1] - a[1]).slice(0, 100);
  try {
    localStorage.setItem(key(id), JSON.stringify(Object.fromEntries(top)));
  } catch {
    // Storage is full or switched off, and the order stays as it was.
  }
}
