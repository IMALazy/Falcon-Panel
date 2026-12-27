// Addresses inside what a stranger wrote about a mod.

// outside gives the web address a link leads to, or "" for anything else.
// CurseForge leads its links through a page of its own, which is skipped.
export function outside(href: string, page: string): string {
  if (!href || href.startsWith("#") || !URL.canParse(href, page)) return "";
  let u = new URL(href, page);
  const inner = /(^|\.)curseforge\.com$/.test(u.hostname) && u.pathname === "/linkout" ? u.searchParams.get("remoteUrl") : null;
  if (inner) {
    let to = inner;
    try {
      to = decodeURIComponent(inner);
    } catch {
      /* it was not encoded twice */
    }
    if (!URL.canParse(to)) return "";
    u = new URL(to);
  }
  return u.protocol === "https:" || u.protocol === "http:" ? u.href : "";
}

// picture is where to load a picture from: the two sites' own directly, all
// others through the panel.
export function picture(src: string, page: string): string {
  const url = src && outside(src, page).replace(/^http:/, "https:");
  if (!url) return "";
  return ["cdn.modrinth.com", "media.forgecdn.net"].includes(new URL(url).host) ? url : `/api/picture?${new URLSearchParams({ url })}`;
}

// video finds the page of an embedded video.
export function video(src: string): string {
  const m = /^(?:https?:)?\/\/(?:www\.)?youtube(?:-nocookie)?\.com\/embed\/([\w-]{5,20})/.exec(src);
  return m ? `https://www.youtube.com/watch?v=${m[1]}` : "";
}
