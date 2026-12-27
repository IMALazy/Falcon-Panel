import { parse, write, type Nbt } from "./nbt.ts";

// What a file turns out to be. Its bytes decide, not only its name.
export type Look =
  | { kind: "text"; text: string; packed: boolean }
  | { kind: "nbt"; nbt: Nbt; packed: boolean; exact: boolean }
  | { kind: "image"; type: string }
  | { kind: "zip"; entries: { name: string; size: number }[] }
  | { kind: "other" };

export const MOST = 32 * 2 ** 20;
const NBT = /\.(dat|dat_old|nbt|schem|schematic|litematic|mcstructure)$/i;
const starts = (raw: Uint8Array, ...b: number[]) => b.every((x, i) => raw[i] === x);
const word = (raw: Uint8Array, from: number, s: string) => [...s].every((c, i) => raw[from + i] === c.charCodeAt(0));

async function through(raw: Uint8Array, how: CompressionStream | DecompressionStream, most = Infinity): Promise<Uint8Array<ArrayBuffer>> {
  const parts: Uint8Array<ArrayBuffer>[] = [];
  let size = 0;
  const from = new Blob([raw as Uint8Array<ArrayBuffer>]).stream().pipeThrough(how as TransformStream<Uint8Array<ArrayBuffer>, Uint8Array<ArrayBuffer>>).getReader();
  for (let r; !(r = await from.read()).done; ) {
    size += r.value.length;
    if (size > most) {
      from.cancel().catch(() => {});
      throw new Error("size");
    }
    parts.push(r.value);
  }
  return new Uint8Array(await new Blob(parts).arrayBuffer());
}
export const pack = (raw: Uint8Array) => through(raw, new CompressionStream("gzip"));

// contents lists a zip or jar from the directory at its end.
function contents(raw: Uint8Array): { name: string; size: number }[] | null {
  const view = new DataView(raw.buffer, raw.byteOffset, raw.byteLength);
  let end = raw.length - 22;
  while (end >= Math.max(0, raw.length - 65557) && view.getUint32(end, true) !== 0x06054b50) end--;
  if (end < 0 || view.getUint32(end, true) !== 0x06054b50) return null;
  const out = [];
  let at = view.getUint32(end + 16, true);
  for (let i = view.getUint16(end + 10, true); i > 0; i--) {
    if (at + 46 > raw.length || view.getUint32(at, true) !== 0x02014b50) return null;
    const n = view.getUint16(at + 28, true);
    const name = new TextDecoder().decode(raw.subarray(at + 46, at + 46 + n));
    if (!name.endsWith("/")) out.push({ name, size: view.getUint32(at + 24, true) });
    at += 46 + n + view.getUint16(at + 30, true) + view.getUint16(at + 32, true);
  }
  return out.sort((a, b) => a.name.localeCompare(b.name));
}

export async function look(name: string, file: Uint8Array): Promise<Look> {
  if (starts(file, 0x89, 0x50, 0x4e, 0x47)) return { kind: "image", type: "image/png" };
  if (starts(file, 0xff, 0xd8, 0xff)) return { kind: "image", type: "image/jpeg" };
  if (word(file, 0, "GIF8")) return { kind: "image", type: "image/gif" };
  if (word(file, 0, "RIFF") && word(file, 8, "WEBP")) return { kind: "image", type: "image/webp" };
  if (starts(file, 0x50, 0x4b)) {
    const entries = contents(file);
    return entries ? { kind: "zip", entries } : { kind: "other" };
  }
  const packed = starts(file, 0x1f, 0x8b);
  let raw = file;
  try {
    if (packed) raw = await through(file, new DecompressionStream("gzip"), MOST);
  } catch {
    return { kind: "other" };
  }
  if (NBT.test(name)) {
    try {
      const nbt = parse(raw);
      const again = write(nbt);
      // Only what comes back the same may be edited.
      return { kind: "nbt", nbt, packed, exact: again.length === raw.length && again.every((b, i) => b === raw[i]) };
    } catch {
      // not NBT after all
    }
  }
  if (raw.includes(0)) return { kind: "other" };
  try {
    return { kind: "text", text: new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(raw), packed };
  } catch {
    return { kind: "other" };
  }
}
