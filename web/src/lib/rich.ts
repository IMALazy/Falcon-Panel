import { marked } from "marked";
import { t } from "./i18n.svelte";
import { outside, picture, video } from "./links";

// Shows what a stranger wrote about a mod. The text is read into a document
// that runs nothing and loads nothing, and only what is known to be harmless is
// made anew from it. No attribute is ever copied without looking at it.

const SAME = new Set(["p", "br", "hr", "strong", "b", "em", "i", "u", "s", "del", "ins", "sub", "sup", "code", "pre", "kbd", "blockquote", "ul", "ol", "li", "table", "thead", "tbody", "tr", "th", "td", "details", "summary", "dl", "dt", "dd"]);
const GONE = new Set(["script", "style", "template", "noscript", "object", "embed", "svg", "math", "form", "input", "button", "select", "textarea", "audio", "title", "link", "meta", "base"]);
const DEEP = 60;

function link(href: string): HTMLAnchorElement {
  const a = document.createElement("a");
  a.href = href;
  a.target = "_blank";
  a.rel = "noreferrer nofollow";
  return a;
}

function image(from: Element, page: string): Node | null {
  const src = picture(from.getAttribute("src") ?? "", page);
  if (!src) return null;
  const img = document.createElement("img");
  img.alt = from.getAttribute("alt") ?? "";
  img.loading = "lazy";
  img.decoding = "async";
  const width = parseInt(from.getAttribute("width") ?? "", 10);
  if (width > 0 && width < 2000 && !from.getAttribute("width")!.includes("%")) img.width = width;
  // Badges are often SVG, which is not shown. Their words are.
  img.onerror = () => img.replaceWith(img.alt);
  img.src = src;
  return img;
}

function copy(from: Node, into: Node, page: string, deep: number) {
  for (const n of from.childNodes) {
    if (n.nodeType === Node.TEXT_NODE) into.appendChild(document.createTextNode(n.nodeValue ?? ""));
    if (!(n instanceof Element) && n.nodeType !== Node.ELEMENT_NODE) continue;
    const e = n as Element;
    const name = e.localName;
    if (GONE.has(name) || deep > DEEP) continue;
    let to: Node | null = null;
    const heading = /^h([1-6])$/.exec(name);
    if (name === "img") {
      const img = image(e, page);
      if (img) into.appendChild(img);
      continue;
    } else if (name === "iframe" || name === "video") {
      const href = video(e.getAttribute("src") ?? "");
      if (!href) continue;
      const a = link(href);
      a.textContent = t("mod.video");
      into.appendChild(a);
      continue;
    } else if (name === "a") {
      const href = outside(e.getAttribute("href") ?? "", page);
      to = href ? link(href) : document.createElement("span");
    } else if (heading) {
      // The page already has headings above these.
      to = document.createElement(`h${Math.min(6, Number(heading[1]) + 2)}`);
    } else if (SAME.has(name)) to = document.createElement(name);
    else if (name === "div" || name === "center" || name === "section" || name === "figure") to = document.createElement("div");
    if (to instanceof HTMLElement && (name === "center" || e.getAttribute("align") === "center" || /text-align:\s*center/.test(e.getAttribute("style") ?? ""))) to.classList.add("middle");
    if (to instanceof HTMLOListElement && Number(e.getAttribute("start")) > 1) to.start = Math.min(1e6, Number(e.getAttribute("start")) | 0);
    copy(e, to ?? into, page, deep + 1);
    if (to instanceof HTMLTableElement) {
      // Wide tables scroll by themselves.
      const box = document.createElement("div");
      box.className = "wide";
      box.tabIndex = 0;
      box.append(to);
      to = box;
    }
    if (to) into.appendChild(to);
  }
}

export function rich(body: string, html: boolean, page: string): DocumentFragment {
  const text = html ? body : marked.parse(body, { async: false, gfm: true });
  const out = document.createDocumentFragment();
  copy(new DOMParser().parseFromString(text, "text/html").body, out, page, 0);
  return out;
}
