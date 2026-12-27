// The page works without this file: every picture is then shown in a row.
const linux = /Linux|X11/.test(navigator.userAgent) && !/Android/.test(navigator.userAgent);
if (linux) {
  const [windows, own] = ["windows", "linux"].map((os) => document.querySelector(`[data-os="${os}"]`));
  windows.before(own);
  windows.classList.add("plain");
  own.classList.remove("plain");
}

const list = document.querySelector(".tabs");
const tabs = [...list.children];
const panel = (tab) => document.getElementById(tab.getAttribute("aria-controls"));
function choose(tab) {
  for (const t of tabs) {
    const on = t === tab;
    t.setAttribute("aria-selected", on);
    t.tabIndex = on ? 0 : -1;
    panel(t).hidden = !on;
  }
}
list.setAttribute("role", "tablist");
list.hidden = false;
for (const [i, tab] of tabs.entries()) {
  tab.setAttribute("role", "tab");
  panel(tab).setAttribute("role", "tabpanel");
  panel(tab).setAttribute("aria-labelledby", tab.id);
  tab.addEventListener("click", () => choose(tab));
  tab.addEventListener("keydown", (e) => {
    const step = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
    if (!step) return;
    e.preventDefault();
    const next = tabs[(i + step + tabs.length) % tabs.length];
    choose(next);
    next.focus();
  });
}
choose(tabs[0]);

for (const copy of navigator.clipboard ? document.querySelectorAll(".copy") : []) {
  const label = copy.textContent;
  copy.hidden = false;
  copy.addEventListener("click", async () => {
    await navigator.clipboard.writeText(copy.closest(".command").querySelector("code").textContent);
    copy.textContent = copy.dataset.done;
    setTimeout(() => (copy.textContent = label), 2000);
  });
}
