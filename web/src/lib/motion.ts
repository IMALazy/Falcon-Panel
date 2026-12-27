import { cubicOut } from "svelte/easing";
import { prefersReducedMotion } from "svelte/motion";

// Every movement here says something: where a thing came from, or what
// changed. All of it is off for people who ask for less motion.
const ms = (n: number) => (prefersReducedMotion.current ? 0 : n);

// A dialog or message arriving and leaving. --veil darkens the page behind.
export const pop = (_: Element) => ({ duration: ms(170), easing: cubicOut, css: (t: number, u: number) => `opacity: ${t}; transform: translateY(${u * 12}px); --veil: ${t * 0.6}` });

// A list opening from the control it belongs to: down, or up when --from says so.
export const drop = (_: Element) => ({ duration: ms(120), easing: cubicOut, css: (t: number, u: number) => `opacity: ${t}; transform: translateY(calc(var(--from, -6px) * ${u}))` });

// Content taking the place of its skeleton. Without one it is simply there: see
// ui/Skeleton.svelte, which counts itself only once it can be seen.
export const waiting = { seen: 0 };
export const reveal = (_: Element) => ({ duration: waiting.seen ? ms(300) : 0, css: (t: number, u: number) => `opacity: ${t}; filter: blur(${u * 2}px)` });

// The skeleton leaving on the spot where the content appears.
export function vanish(node: Element) {
  const from = Number(getComputedStyle(node).opacity);
  const width = (node as HTMLElement).offsetWidth;
  return { duration: from ? ms(300) : 0, css: (t: number, u: number) => `position: absolute; width: ${width}px; opacity: ${t * from}; filter: blur(${u * 2}px); pointer-events: none; animation-delay: 0s` };
}

// A row that was added, deleted or filtered.
export const row = (_: Element) => ({ duration: ms(150), css: (t: number) => `opacity: ${t}` });

// The rows around it closing the gap. For animate:flip.
export const shift = { duration: () => ms(200), easing: cubicOut };

// The same for table rows, whose height may change with the order: flip would
// squeeze their text on the way. Hundreds of rows on the move are only slow,
// and nobody can follow them, so a long list changes at once.
export function glide(_: Element, { from, to }: { from: DOMRect; to: DOMRect }, { count }: { count: number }) {
  const by = from.top - to.top;
  return { duration: by && count <= 100 ? ms(200) : 0, easing: cubicOut, css: (_t: number, u: number) => `transform: translateY(${u * by}px)` };
}

// A number giving way to the next one.
export const swap = (_: Element) => ({ duration: ms(200), css: (t: number) => `opacity: ${t}` });

// What was typed drifting off when it is cleared.
export const dissolve = (_: Element) => ({ duration: ms(180), easing: cubicOut, css: (t: number, u: number) => `visibility: visible; opacity: ${t}; filter: blur(${u * 4}px); transform: translateY(${u * -5}px)` });

// A field that is not accepted. Each swing slows down at its end.
export function refuse(el: Element) {
  if (prefersReducedMotion.current) return;
  const easing = "cubic-bezier(0.22, 1, 0.36, 1)";
  const at = (x: number, offset: number) => ({ transform: `translateX(${x}px)`, offset, easing });
  el.animate([at(0, 0), at(6, 0.2857), at(-6, 0.5714), at(4, 0.7857), at(0, 1)], 280);
}

// A new state crossing the old one along the falcon's diagonal.
export const sweep = (_: Element) => ({ duration: ms(320), easing: cubicOut, css: (t: number) => `clip-path: polygon(0 0, ${t * 140}% 0, ${t * 140 - 40}% 100%, 0 100%)` });

// For transition:slide.
export const unfold = () => ({ duration: ms(170), easing: cubicOut });
