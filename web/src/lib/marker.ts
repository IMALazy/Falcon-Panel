// marker keeps one mark under the chosen child of a box, so it can slide from
// one choice to the next. chosen finds that child; state makes it look again.
export const marker = (chosen: string, _state: unknown) => (box: HTMLElement) => {
  let shown = false;
  const place = () => {
    const el = box.querySelector<HTMLElement>(chosen);
    box.toggleAttribute("data-none", !el);
    if (!el) return;
    for (const [name, v] of [["x", el.offsetLeft], ["y", el.offsetTop], ["w", el.offsetWidth], ["h", el.offsetHeight]] as const) box.style.setProperty(`--${name}`, `${v}px`);
    // A narrow screen scrolls the box itself; keep the choice in sight.
    if (!shown && box.scrollWidth > box.clientWidth) box.scrollTo({ left: el.offsetLeft - (box.clientWidth - el.offsetWidth) / 2 });
    shown = true;
  };
  place();
  const watch = new ResizeObserver(place);
  watch.observe(box);
  for (const c of box.children) watch.observe(c);
  // The first position is where the mark starts, not somewhere it moves to.
  const timer = setTimeout(() => box.setAttribute("data-ready", ""), 60);
  return () => {
    watch.disconnect();
    clearTimeout(timer);
  };
};
