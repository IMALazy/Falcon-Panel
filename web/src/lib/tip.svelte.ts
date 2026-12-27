// The one small label that names a picture. See ui/Tip.svelte.
export const tip = $state<{ now: { text: string; from: HTMLElement } | null }>({ now: null });
let timer = 0;

// say shows words at a button for a moment, for what a click just did.
export function say(from: HTMLElement, text: string) {
  clearTimeout(timer);
  const mine = { text, from };
  tip.now = mine;
  timer = window.setTimeout(() => tip.now?.from === from && tip.now.text === text && (tip.now = null), 1800);
}
