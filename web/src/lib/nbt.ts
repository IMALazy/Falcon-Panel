// NBT is how Minecraft keeps players, worlds and structures: a tree of named
// values with exact types. Java writes it big endian, Bedrock little endian.
// Whatever is read here can be written back byte for byte.

export type Value = number | bigint | string | Node[] | Int8Array | Int32Array | BigInt64Array;
export interface Node {
  name: string;
  type: number;
  value: Value;
  of: number; // what a list holds
}
export interface Nbt {
  root: Node;
  little: boolean;
  version: number | null; // Bedrock's level.dat starts with one
}

export const BYTE = 1, SHORT = 2, INT = 3, LONG = 4, FLOAT = 5, DOUBLE = 6, BYTES = 7, STRING = 8, LIST = 9, COMPOUND = 10, INTS = 11, LONGS = 12;
export const holds = (n: Node) => n.type === LIST || n.type === COMPOUND;
export const inside = (n: Node) => (holds(n) ? (n.value as Node[]) : []);

const DEEP = 512;

function reader(raw: Uint8Array, little: boolean, at: number) {
  const view = new DataView(raw.buffer, raw.byteOffset, raw.byteLength);
  const need = (n: number) => {
    if (n < 0 || at + n > raw.length) throw new Error("nbt");
    at += n;
    return at - n;
  };
  const int = () => view.getInt32(need(4), little);
  function text(): string {
    const n = view.getUint16(need(2), little);
    const b = raw.subarray(need(n), at);
    if (little) return new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(b);
    // Java's own UTF-8 keeps each half of a pair by itself.
    let s = "";
    for (let i = 0; i < n; ) {
      const c = b[i];
      if (c < 0x80) (s += String.fromCharCode(c)), i++;
      else if (c >> 5 === 6 && i + 1 < n) (s += String.fromCharCode(((c & 31) << 6) | (b[i + 1] & 63))), (i += 2);
      else if (c >> 4 === 14 && i + 2 < n) (s += String.fromCharCode(((c & 15) << 12) | ((b[i + 1] & 63) << 6) | (b[i + 2] & 63))), (i += 3);
      else throw new Error("nbt");
    }
    return s;
  }
  function node(type: number, name: string, depth: number): Node {
    if (depth > DEEP) throw new Error("nbt");
    let value: Value;
    let of = 0;
    switch (type) {
      case BYTE: value = view.getInt8(need(1)); break;
      case SHORT: value = view.getInt16(need(2), little); break;
      case INT: value = int(); break;
      case LONG: value = view.getBigInt64(need(8), little); break;
      case FLOAT: value = view.getFloat32(need(4), little); break;
      case DOUBLE: value = view.getFloat64(need(8), little); break;
      case STRING: value = text(); break;
      case BYTES: { const n = int(); const from = need(n); value = new Int8Array(raw.slice(from, from + n).buffer); break; }
      case INTS: { const n = int(); const from = need(n * 4); value = Int32Array.from({ length: n }, (_, i) => view.getInt32(from + i * 4, little)); break; }
      case LONGS: { const n = int(); const from = need(n * 8); value = BigInt64Array.from({ length: n }, (_, i) => view.getBigInt64(from + i * 8, little)); break; }
      case LIST: {
        of = view.getUint8(need(1));
        const n = Math.max(0, int());
        if (n > raw.length - at || (n && !of)) throw new Error("nbt");
        value = [];
        for (let i = 0; i < n; i++) value.push(node(of, "", depth + 1));
        break;
      }
      case COMPOUND: {
        value = [];
        for (let k; (k = view.getUint8(need(1))); ) value.push(node(k, text(), depth + 1));
        break;
      }
      default: throw new Error("nbt");
    }
    return { name, type, value, of };
  }
  return { root: () => node(view.getUint8(need(1)), text(), 0), end: () => at === raw.length };
}

// parse reads unpacked bytes, and throws when they are not NBT.
export function parse(raw: Uint8Array): Nbt {
  const view = new DataView(raw.buffer, raw.byteOffset, raw.byteLength);
  const headed = raw.length > 8 && view.getInt32(4, true) === raw.length - 8;
  for (const [little, at] of [[false, 0], [true, 0], [true, 8]] as const) {
    if ((at && !headed) || (raw[at] !== COMPOUND && raw[at] !== LIST)) continue;
    try {
      const r = reader(raw, little, at);
      const root = r.root();
      if (r.end()) return { root, little, version: at ? view.getInt32(0, true) : null };
    } catch {
      // perhaps the other kind
    }
  }
  throw new Error("nbt");
}

export function encode(s: string, little: boolean): Uint8Array {
  if (little) return new TextEncoder().encode(s);
  const out: number[] = [];
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i);
    if (c && c < 0x80) out.push(c);
    else if (c < 0x800) out.push(0xc0 | (c >> 6), 0x80 | (c & 63));
    else out.push(0xe0 | (c >> 12), 0x80 | ((c >> 6) & 63), 0x80 | (c & 63));
  }
  return Uint8Array.from(out);
}

export function write({ root, little, version }: Nbt): Uint8Array<ArrayBuffer> {
  let raw = new Uint8Array(1 << 16);
  let view = new DataView(raw.buffer);
  let at = version === null ? 0 : 8;
  const room = (n: number) => {
    if (at + n > raw.length) {
      const more = new Uint8Array(Math.max(raw.length * 2, at + n));
      more.set(raw);
      raw = more;
      view = new DataView(raw.buffer);
    }
    at += n;
    return at - n;
  };
  const byte = (n: number) => { const i = room(1); view.setUint8(i, n); };
  const int = (n: number) => { const i = room(4); view.setInt32(i, n, little); };
  const text = (s: string) => {
    const b = encode(s, little);
    const i = room(2 + b.length);
    view.setUint16(i, b.length, little);
    raw.set(b, i + 2);
  };
  function body(n: Node) {
    const v = n.value;
    let i;
    switch (n.type) {
      case BYTE: i = room(1); view.setInt8(i, v as number); break;
      case SHORT: i = room(2); view.setInt16(i, v as number, little); break;
      case INT: int(v as number); break;
      case LONG: i = room(8); view.setBigInt64(i, v as bigint, little); break;
      case FLOAT: i = room(4); view.setFloat32(i, v as number, little); break;
      case DOUBLE: i = room(8); view.setFloat64(i, v as number, little); break;
      case STRING: text(v as string); break;
      case BYTES: { const a = v as Int8Array; int(a.length); i = room(a.length); raw.set(new Uint8Array(a.buffer, a.byteOffset, a.length), i); break; }
      case INTS: { const a = v as Int32Array; int(a.length); a.forEach(int); break; }
      case LONGS: { const a = v as BigInt64Array; int(a.length); for (const x of a) { i = room(8); view.setBigInt64(i, x, little); } break; }
      case LIST: byte(n.of); int((v as Node[]).length); (v as Node[]).forEach(body); break;
      case COMPOUND: for (const c of v as Node[]) { byte(c.type); text(c.name); body(c); } byte(0); break;
    }
  }
  byte(root.type);
  text(root.name);
  body(root);
  if (version !== null) {
    view.setInt32(0, version, true);
    view.setInt32(4, at - 8, true);
  }
  return raw.slice(0, at);
}

const RANGE: Record<number, bigint> = { [BYTE]: 7n, [SHORT]: 15n, [INT]: 31n, [LONG]: 63n };

function whole(type: number, text: string): bigint | null {
  if (!/^\s*[-+]?\d+\s*$/.test(text)) return null;
  const n = BigInt(text.trim().replace(/^\+/, ""));
  const top = 1n << RANGE[type];
  return n >= -top && n < top ? n : null;
}

// read turns typed words into a value of a type, or null when they do not fit.
export function read(type: number, text: string, little = false): Value | null {
  switch (type) {
    case BYTE:
    case SHORT:
    case INT: {
      const n = whole(type, text);
      return n === null ? null : Number(n);
    }
    case LONG:
      return whole(type, text);
    case FLOAT:
    case DOUBLE: {
      const n = Number(text.trim().replace(",", "."));
      const v = type === FLOAT ? Math.fround(n) : n;
      return text.trim() && Number.isFinite(v) ? v : null;
    }
    case STRING:
      return encode(text, little).length < 65536 ? text : null;
    case BYTES:
    case INTS:
    case LONGS: {
      const parts = text.trim() ? text.split(",").map((x) => whole(type === BYTES ? BYTE : type === INTS ? INT : LONG, x)) : [];
      if (parts.includes(null)) return null;
      const all = parts as bigint[];
      return type === LONGS ? BigInt64Array.from(all) : type === INTS ? Int32Array.from(all, Number) : Int8Array.from(all, Number);
    }
    case LIST:
    case COMPOUND:
      return [];
  }
  return null;
}

// show writes a single value the way read understands it.
export function show(n: Node): string {
  if (n.type === FLOAT) {
    // The shortest number that is still the same float: 0.1, not 0.10000000149.
    const v = n.value as number;
    for (let p = 1; p < 9; p++) if (Math.fround(Number(v.toPrecision(p))) === v) return String(Number(v.toPrecision(p)));
    return String(v);
  }
  if (Object.is(n.value, -0)) return "-0";
  return n.type === BYTES || n.type === INTS || n.type === LONGS ? (n.value as Int32Array).join(", ") : String(n.value);
}

// snbt is the text form that commands in the game take.
export function snbt(n: Node): string {
  const quote = (s: string) => `"${s.replace(/[\\"]/g, "\\$&").replace(/\n/g, "\\n")}"`;
  const tail = ({ [BYTE]: "b", [SHORT]: "s", [LONG]: "L", [FLOAT]: "f", [DOUBLE]: "d" } as Record<number, string>)[n.type] ?? "";
  switch (n.type) {
    case STRING: return quote(n.value as string);
    case LIST: return `[${inside(n).map(snbt).join(",")}]`;
    case COMPOUND: return `{${inside(n).map((c) => `${/^[\w.+-]+$/.test(c.name) ? c.name : quote(c.name)}:${snbt(c)}`).join(",")}}`;
    case BYTES: return `[B;${[...(n.value as Int8Array)].map((x) => x + "b").join(",")}]`;
    case INTS: return `[I;${(n.value as Int32Array).join(",")}]`;
    case LONGS: return `[L;${[...(n.value as BigInt64Array)].map((x) => x + "L").join(",")}]`;
  }
  return show(n) + tail;
}

export const twin = (n: Node): Node => ({ ...n, value: Array.isArray(n.value) ? n.value.map(twin) : typeof n.value === "object" ? (n.value.slice() as Value) : n.value });
