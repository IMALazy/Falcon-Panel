import { cubicOut } from "svelte/easing";
import { prefersReducedMotion } from "svelte/motion";

// Every movement here says something: where a thing came from, or what
// changed. All of it is off for people who ask for less motion.
const ms = (n: number) => (prefersReducedMotion.current ? 0 : n);

// A dialog or message arriving and leaving. --veil darkens the page behind.
export const pop = (_: Element) => ({ duration: ms(170), easing: cubicOut, css: (t: number, u: number) => `opacity: ${t}; transform: translateY(${u * 12}px); --veil: ${t * 0.6}` });

// A list opening from the control it belongs to: down, or up when --from says so.
export const drop = (_: Element) => ({ duration: ms(120), easing: cubicOut, css: (t: number, u: number) => `opacity: ${t}; transform: translateY(calc(var(--from, -6px) * ${u}))` });

// A row that was added, deleted or filtered.
export const row = (_: Element) => ({ duration: ms(150), css: (t: number) => `opacity: ${t}` });

// The rows around it closing the gap. For animate:flip.
export const shift = { duration: () => ms(200), easing: cubicOut };

// A new state crossing the old one along the falcon's diagonal.
export const sweep = (_: Element) => ({ duration: ms(320), easing: cubicOut, css: (t: number) => `clip-path: polygon(0 0, ${t * 140}% 0, ${t * 140 - 40}% 100%, 0 100%)` });

// For transition:slide.
export const unfold = () => ({ duration: ms(170), easing: cubicOut });
