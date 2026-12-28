export interface Item {
  label: string;
  run?: () => void;
  // A link instead of an action.
  href?: string;
  download?: boolean;
  danger?: boolean;
  // One of several to choose from, and whether it is the chosen one.
  on?: boolean;
}

export interface Open {
  label: string;
  items: Item[];
  // Where the pointer was, or under the button it belongs to.
  at: { x: number; y: number } | null;
  from: HTMLElement | null;
}

export const menu = $state<{ now: Open | null }>({ now: null });

export function openMenu(label: string, items: Item[], from: HTMLElement | null, at: Open["at"] = null) {
  menu.now = items.length ? { label, items, from, at } : null;
}

// toggleMenu is for a button: a second click closes its menu again.
export function toggleMenu(label: string, items: Item[], from: HTMLElement) {
  if (menu.now?.from === from) menu.now = null;
  else openMenu(label, items, from);
}
