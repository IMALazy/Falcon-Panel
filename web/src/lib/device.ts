// device turns what a browser calls itself into something people recognise,
// such as "Chrome, Windows". It is a hint and nothing is decided by it.
const programs: [RegExp, string][] = [
  [/Edg/, "Edge"],
  [/OPR|Opera/, "Opera"],
  [/SamsungBrowser/, "Samsung Internet"],
  [/Firefox|FxiOS/, "Firefox"],
  [/Chrome|CriOS|Chromium/, "Chrome"],
  [/Safari/, "Safari"],
  [/curl/i, "curl"],
];
const systems: [RegExp, string][] = [
  [/iPhone|iPod/, "iPhone"],
  [/iPad/, "iPad"],
  [/Android/, "Android"],
  [/Windows/, "Windows"],
  [/CrOS/, "ChromeOS"],
  [/Mac OS|Macintosh/, "macOS"],
  [/Linux|X11/, "Linux"],
];

export function device(agent: string): string {
  const first = (list: [RegExp, string][]) => list.find(([r]) => r.test(agent))?.[1];
  return [first(programs), first(systems)].filter(Boolean).join(", ") || agent.slice(0, 40);
}
