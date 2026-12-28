// The thin line at the very top of the window. It runs while something is on
// its way that a person asked for. index.html holds it, so it is there before
// this program has arrived, already running.
const bar = document.getElementById("bar") as HTMLElement;
let shown = true;
let going = 0;
let timer = 0;
let hushed = false;

bar.onanimationend = (e) => e.animationName === "arrive" && (bar.className = "");

function start() {
  if (shown) return;
  shown = true;
  bar.style.transform = "";
  bar.className = "going";
  // To the front again: a popup may have opened since.
  bar.hidePopover();
  bar.showPopover();
}

function end() {
  if (--going) return;
  clearTimeout(timer);
  if (!shown) return;
  shown = false;
  bar.style.transform = getComputedStyle(bar).transform; // go on from where it is
  bar.className = "done";
}

// track shows the line until p has ended. What comes back at once needs none.
export function track<T>(p: Promise<T>, wait = 100): Promise<T> {
  if (hushed) return p;
  going++;
  clearTimeout(timer);
  timer = window.setTimeout(start, wait);
  p.then(end, end);
  return p;
}

// quietly is for what the page asks by itself, again and again: f's requests
// do not show.
export function quietly(f: () => unknown) {
  hushed = true;
  try {
    f();
  } finally {
    hushed = false;
  }
}

// turned says that another page was opened. Most have their data within a
// moment, and the line still shows that something happened.
export function turned() {
  track(new Promise((done) => setTimeout(done, 250)), 0);
}
