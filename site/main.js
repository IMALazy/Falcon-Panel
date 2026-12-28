// The page works without this file: every picture is then shown in a row, and
// nothing moves.
const root = document.documentElement;
const all = (selector) => [...document.querySelectorAll(selector)];
const clamp = (n) => Math.min(1, Math.max(0, n));

const linux = /Linux|X11/.test(navigator.userAgent) && !/Android/.test(navigator.userAgent);
for (const actions of linux ? all(".actions") : []) {
  const [windows, own] = actions.children;
  windows.before(own);
  windows.classList.add("plain");
  own.classList.remove("plain");
}

// Tabs. While the page flies, scrolling chooses the tab, and choosing a tab
// scrolls there.
const calm = matchMedia("(prefers-reduced-motion: reduce)");
const list = document.querySelector(".tabs");
const tabs = [...list.children];
const shots = tabs.map((tab) => document.getElementById(tab.getAttribute("aria-controls")));
const scene = document.querySelector(".scene");
let flying, chosen, start, step;
function choose(n) {
  chosen = n;
  for (const [i, tab] of tabs.entries()) {
    const on = i === n;
    tab.setAttribute("aria-selected", on);
    tab.tabIndex = on ? 0 : -1;
    shots[i].classList.toggle("on", on);
    shots[i].hidden = !flying && !on;
    shots[i].ariaHidden = flying && !on ? "true" : null;
  }
  list.scrollTo({ left: tabs[n].offsetLeft - 20, behavior: "smooth" });
}
const pick = (n) => (flying ? scrollTo({ top: start + n * step, behavior: "smooth" }) : choose(n));
list.setAttribute("role", "tablist");
list.hidden = false;
list.parentElement.classList.add("ready");
for (const [i, tab] of tabs.entries()) {
  tab.setAttribute("role", "tab");
  shots[i].setAttribute("role", "tabpanel");
  shots[i].setAttribute("aria-labelledby", tab.id);
  tab.addEventListener("click", () => pick(i));
  tab.addEventListener("keydown", (e) => {
    const by = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key];
    if (!by) return;
    e.preventDefault();
    const next = (i + by + tabs.length) % tabs.length;
    pick(next);
    tabs[next].focus({ preventScroll: true });
  });
}

// The scrollbar.
const marks = all("[data-mark]");
let bar, rail, thumb;
if (matchMedia("(hover: hover) and (pointer: fine)").matches) {
  bar = document.createElement("div");
  bar.className = "scrollbar";
  bar.ariaHidden = "true"; // the keyboard and screen readers scroll the page itself
  rail = bar.appendChild(document.createElement("div"));
  rail.className = "rail";
  for (const part of marks) {
    const mark = rail.appendChild(document.createElement("b"));
    mark.appendChild(document.createElement("span")).textContent = part.dataset.mark;
  }
  thumb = rail.appendChild(document.createElement("div"));
  thumb.className = "thumb";
  thumb.innerHTML = '<svg viewBox="0 0 100.3 68.6"><use href="#falcon"/></svg>';
  document.body.append(bar);
  root.classList.add("bar");

  let grip = 0; // from the pointer to the middle of the falcon
  const drag = (e) => {
    const box = rail.getBoundingClientRect();
    scrollTo({ top: clamp((e.clientY - grip - box.top) / box.height) * end, behavior: "instant" });
  };
  bar.addEventListener("pointerdown", (e) => {
    if (e.button) return;
    e.preventDefault();
    const mark = e.target.closest("b");
    if (mark && !e.target.closest(".thumb")) {
      scrollTo({ top: tops[[...rail.children].indexOf(mark)], behavior: "smooth" });
      return;
    }
    const box = thumb.getBoundingClientRect();
    grip = e.target.closest(".thumb") ? e.clientY - (box.top + box.height / 2) : 0;
    bar.setPointerCapture(e.pointerId);
    bar.classList.add("held");
    drag(e);
  });
  bar.addEventListener("pointermove", (e) => bar.classList.contains("held") && drag(e));
  bar.addEventListener("lostpointercapture", () => bar.classList.remove("held"));
}

// Where everything is, measured only when the layout changes. Offsets do not
// see the transforms below, so moving a part never changes its own measure.
let end = 1;
let tops = [];
let parts = [];
let rows = [];
function place(element) {
  let y = 0;
  for (let e = element; e; e = e.offsetParent) y += e.offsetTop;
  return y;
}
function measure() {
  const high = root.clientHeight;
  const flies = !calm.matches && high >= 560;
  if (flies !== flying) {
    flying = flies;
    root.classList.toggle("fly", flying);
    choose(chosen ?? 0);
  }
  end = Math.max(1, root.scrollHeight - high);
  start = place(scene);
  step = (scene.offsetHeight - high) / (tabs.length - 0.6);
  // Each part goes from 0 to 1 while the page scrolls from one place to the other.
  const part = (selector, from, to) =>
    all(selector).map((e) => {
      const y = place(e);
      return { e, from: from(y, e), to: Math.min(end, to(y, e)) };
    });
  parts = [
    ...part(".stage", () => 0, (y, e) => y + e.offsetHeight),
    ...part(".kinds", (y) => y - high * 0.95, (y) => y - high * 0.4),
    ...part(".band", (y) => y - high, (y, e) => y + e.offsetHeight),
    ...part("footer", (y) => y - high, () => end),
  ];
  rows = all(".row:not(.seen)").map((e) => ({ e, from: place(e) - high * 0.88 }));
  tops = marks.map((e) => Math.min(end, e === scene ? start : place(e)));
  if (bar) tops.forEach((y, i) => (rail.children[i].style.top = `${(y / end) * 100}%`));
  follow();
}

let shown = scrollY; // follows the page a little later, which evens out a mouse wheel
let before = scrollY;
let frame = 0;
function draw() {
  shown += (scrollY - shown) * 0.18;
  if (Math.abs(scrollY - shown) < 0.4) shown = scrollY;
  frame = shown === scrollY ? 0 : requestAnimationFrame(draw);
  if (!flying) return;
  for (const p of parts) p.e.style.setProperty("--p", clamp((shown - p.from) / (p.to - p.from)).toFixed(4));
  // A row opens once, by itself, so that no text stays half cut.
  rows = rows.filter(({ e, from }) => shown < from || e.classList.add("seen"));
  const at = (shown - start) / step;
  shots.forEach((shot, i) => shot.style.setProperty("--q", i ? clamp((at - i + 0.7) / 0.6).toFixed(4) : 1));
  const now = Math.min(tabs.length - 1, Math.max(0, Math.floor(at + 0.4)));
  if (now !== chosen) choose(now);
}
function follow() {
  frame ||= requestAnimationFrame(draw);
  if (!bar) return;
  thumb.style.top = `${clamp(scrollY / end) * 100}%`;
  if (Math.abs(scrollY - before) > 2) bar.classList.toggle("up", scrollY < before);
  before = scrollY;
  const here = tops.findLastIndex((y) => scrollY >= y - 2);
  tops.forEach((_, i) => rail.children[i].classList.toggle("here", i === here));
}
measure();
addEventListener("scroll", follow, { passive: true });
calm.addEventListener("change", measure);
new ResizeObserver(measure).observe(document.body);
addEventListener("resize", measure);

for (const copy of navigator.clipboard ? all(".copy") : []) {
  const label = copy.textContent;
  copy.hidden = false;
  copy.addEventListener("click", async () => {
    await navigator.clipboard.writeText(copy.closest(".command").querySelector("code").textContent);
    copy.textContent = copy.dataset.done;
    setTimeout(() => (copy.textContent = label), 2000);
  });
}
