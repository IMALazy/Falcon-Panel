import { pace } from "../src/lib/ticks.ts";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";
import { known, next, online, typed } from "../src/lib/commands.ts";
import { device } from "../src/lib/device.ts";
import { diff, type Row } from "../src/lib/diff.ts";
import { recent, SPAN } from "../src/lib/events.ts";
import { matches } from "../src/lib/filter.ts";
import { look, pack } from "../src/lib/look.ts";
import { bits, entries, found, kind, level, parts, passes, pieces, step } from "../src/lib/logs.ts";
import { parse, read, show, snbt, write, type Node, type Value } from "../src/lib/nbt.ts";
import { outside, picture, video } from "../src/lib/links.ts";
import { notes } from "../src/lib/notes.ts";
import { ready } from "../src/lib/share.ts";
import { asText, fromText, sorted, turn, type Entry } from "../src/lib/sort.ts";
import { pages } from "../src/lib/pages.ts";

const line = (s: string, k?: "sys" | "cmd", t = 0) => ({ n: 1, t, s, k });

test("how fast a server feels", () => {
  assert.equal(pace({ tps: 20, mspt: 4.2 }), "good");
  assert.equal(pace({ tps: 19.4 }), "good");
  assert.equal(pace({ tps: 20, mspt: 61 }), "slow");
  assert.equal(pace({ tps: 17.5, mspt: 57 }), "slow");
  assert.equal(pace({ tps: 9.8, mspt: 102 }), "bad");
});

test("log levels", () => {
  assert.equal(level(line("[12:00:00] [main/ERROR]: no")), "error");
  assert.equal(level(line("Caused by: java.lang.Error")), "error");
  assert.equal(level(line("[12:00:00 WARN]: hm")), "warn");
  assert.equal(level(line("say ERROR]", "cmd")), "cmd");
  assert.ok(passes(line("[a/ERROR]"), "warn"));
  assert.ok(!passes(line("[a/WARN]"), "error"));
  assert.ok(!passes(line("starting", "sys"), "warn"));
});

test("a log line is taken apart", () => {
  assert.deepEqual(parts("[12:00:00] [Server thread/INFO]: [Lithium] hi"), { time: "[12:00:00]", thread: "Server thread/", tag: "INFO]:", text: "[Lithium] hi" });
  assert.deepEqual(parts("[27Dec2026 12:00:00.123] [main/WARN] [mixin/]: hm"), { time: "[27Dec2026 12:00:00.123]", thread: "main/", tag: "WARN] [mixin/]:", text: "hm" });
  assert.deepEqual(parts("[12:00:00 INFO]: [Essentials] hi"), { time: "[12:00:00 INFO]:", thread: "", tag: "", text: "[Essentials] hi" });
  assert.deepEqual(parts("[2026-12-27 12:00:00:123 INFO] [Scripting] hi"), { time: "[2026-12-27 12:00:00:123 INFO]", thread: "", tag: "", text: "[Scripting] hi" });
  assert.equal(parts("Starting net.fabricmc.loader"), null);
});

test("chat, players and commands", () => {
  const of = (s: string) => kind(line("[12:00:00] [Server thread/INFO]: " + s));
  assert.equal(of("<Budi> I left the game"), "chat");
  assert.equal(of("[Not Secure] <Budi> hi"), "chat");
  assert.equal(of("[Not Secure] [Server] hi"), "chat");
  assert.equal(of("Budi joined the game"), "players");
  assert.equal(of("Budi lost connection: Timed out"), "players");
  assert.equal(of("[Budi: Set the time to 0]"), "commands");
  assert.equal(of("[Lithium] Loaded: 3"), "");
  assert.equal(kind(line("[12:00:00 INFO]: Budi issued server command: /tp")), "commands");
  assert.equal(kind(line("[2026-12-27 12:00:00:1 INFO] Player connected: Budi, xuid: 1")), "players");
  assert.equal(kind(line("time set day", "cmd")), "commands");
});

test("stack traces fold and repeats are counted", () => {
  let n = 0;
  const all = (...s: string[]) => entries(s.map((x) => ({ n: ++n, t: 0, s: x })));
  const error = (at: string) => [`[12:00:0${at}] [main/ERROR]: Broken`, "java.lang.RuntimeException: a", "\tat a.B.c(B.java:1)", "\tat a.B.d(B.java:2)", "Caused by: java.io.IOException: b", "\t... 2 more"];
  const [e, next] = all(...error("1"), ...error("2"), "[12:00:03] [main/INFO]: on");
  assert.equal(e.times, 2);
  assert.equal(e.n, 1);
  assert.equal(e.line.n, 7);
  assert.equal(e.more[0].s, "java.lang.RuntimeException: a");
  assert.equal(e.rest.length, 4);
  assert.equal(e.cause?.s, "Caused by: java.io.IOException: b");
  assert.equal(next.line.s, "[12:00:03] [main/INFO]: on");
  assert.equal(all("[12:00:01 INFO]: a", "[12:00:02 INFO]: a", "[12:00:03 WARN]: a").length, 2);
  assert.equal(all(" | |", " | |").length, 2); // a drawing
  assert.equal(all("[12:00:01] [main/ERROR]: x", "Caused by: y").length, 1);
  assert.equal(entries([line("stop", "cmd"), line("stop", "cmd")]).length, 2);
});

test("search is plain text and ignores case", () => {
  assert.deepEqual(pieces("Mod.jar and mod.JAR", "mod.jar"), ["", "Mod.jar", " and ", "mod.JAR", ""]);
  assert.ok(!found("modxjar", "mod.jar"));
  assert.ok(found("a (b) [c]", "(b) ["));
  assert.ok(!found("anything", ""));
});

test("stepping wraps around and survives lines that are gone", () => {
  assert.equal(step([1, 5, 9], 9, 1), 1);
  assert.equal(step([1, 5, 9], 1, -1), 9);
  assert.equal(step([5, 9], 1, 1), 9);
  assert.equal(step([], 1, 1), null);
});

const short = (r: Row[]) => r.map((x) => x.kind + x.text).join("|");

test("diff", () => {
  assert.deepEqual(diff("a\nb", "a\nb"), []);
  assert.deepEqual(diff("a\r\nb", "a\nb"), []);
  assert.equal(short(diff("a\nb\nc", "a\nx\nc")), " a|-b|+x| c");
  assert.equal(short(diff("", "a")), "-|+a");
  assert.equal(short(diff("1\n2\n3\n4\n5\n6", "1\n2\n3\n4\n5\n6\né")), "~| 4| 5| 6|+é");
  assert.deepEqual(diff("a\nb", "b")[0], { kind: "-", text: "a", old: 1 });
});

// Applying the rows of any diff must give back both texts.
test("diff loses nothing", () => {
  let seed = 7;
  const random = (n: number) => (seed = (seed * 48271) % 2147483647) % n;
  for (let i = 0; i < 500; i++) {
    const make = () => Array.from({ length: 1 + random(12) }, () => "abc"[random(3)]);
    const [a, b] = [make(), make()];
    const rows = diff(a.join("\n"), b.join("\n"));
    if (!rows.length) assert.deepEqual(a, b);
    // Lines that are left out must be the same in both.
    const left: string[] = [];
    const right: string[] = [];
    rows.forEach((r, n) => {
      if (r.kind === "~") {
        const next = rows[n + 1];
        const hidden = next ? (next.old ?? 0) + (next.new ?? 0) - 2 - left.length - right.length : a.length + b.length - left.length - right.length;
        const [from, to] = [left.length, right.length];
        assert.equal(hidden % 2, 0);
        left.push(...a.slice(from, from + hidden / 2));
        right.push(...b.slice(to, to + hidden / 2));
        assert.deepEqual(left.slice(from), right.slice(to));
        return;
      }
      if (r.kind !== "+") left.push(r.text), assert.equal(r.old, left.length);
      if (r.kind !== "-") right.push(r.text), assert.equal(r.new, right.length);
    });
    if (rows.length) assert.deepEqual([left, right], [a, b]);
  }
});

test("diff of big and unrelated texts stays quick", () => {
  const many = (p: string) => Array.from({ length: 50_000 }, (_, i) => p + i).join("\n");
  const start = Date.now();
  assert.equal(diff(many("a"), many("b")).length, 100_000);
  assert.ok(Date.now() - start < 5000);
});

test("only recent notes from Falcon are activity", () => {
  const lines = [line("old", "sys", 1), line("backup", "sys", SPAN + 10), line("text", undefined, SPAN + 11), line("say hi", "cmd", SPAN + 12), line("stopped", "sys", SPAN + 20)];
  const r = recent(lines, [{ t: SPAN + 15, cpu: 0, mem: 0 }]);
  assert.equal(r.end, SPAN + 20);
  assert.deepEqual(r.events.map((l) => l.s), ["stopped", "backup"]);
  assert.deepEqual(recent([], []), { end: 0, events: [] });
});

test("server filter", () => {
  assert.ok(matches("", "Survival"));
  assert.ok(matches("vps surv", "Survival", "VPS Jakarta"));
  assert.ok(!matches("creative", "Survival"));
});

test("page numbers keep one width", () => {
  assert.deepEqual(pages(1, 3, 5), [1, 2, 3]);
  assert.deepEqual(pages(1, 40, 7), [1, 2, 3, 4, 5, 0, 40]);
  assert.deepEqual(pages(20, 40, 7), [1, 0, 19, 20, 21, 0, 40]);
  assert.deepEqual(pages(40, 40, 7), [1, 0, 36, 37, 38, 39, 40]);
  for (let n = 1; n <= 12; n++) {
    const row = pages(n, 12, 5);
    assert.equal(row.length, 5);
    assert.ok(row.includes(n), `${n} in ${row}`);
  }
});

const leaf = (name: string, type: number, value: Value, of = 0): Node => ({ name, type, value, of });
const sample = (): Node =>
  leaf("", 10, [
    leaf("b", 1, -128),
    leaf("s", 2, 32767),
    leaf("i", 3, -5),
    leaf("l", 4, 9223372036854775807n),
    leaf("f", 5, Math.fround(0.1)),
    leaf("d", 6, 0.1),
    leaf("bytes", 7, Int8Array.of(-1, 2)),
    leaf("text", 8, "Zi\0 😀 é 漢"),
    leaf("list", 9, [leaf("", 10, [leaf("id", 8, "minecraft:stone")]), leaf("", 10, [])], 10),
    leaf("none", 9, [], 0),
    leaf("ints", 11, Int32Array.of(1, -2)),
    leaf("longs", 12, BigInt64Array.of(1n, -2n)),
  ]);

test("nbt comes back byte for byte, in all three kinds", () => {
  for (const [little, version] of [[false, null], [true, null], [true, 10]] as const) {
    const raw = write({ root: sample(), little, version });
    const got = parse(raw);
    assert.deepEqual(got, { root: sample(), little, version });
    assert.deepEqual(write(got), raw);
  }
  // Written out by hand: a group named "a" holding the short x = 258.
  const java = Uint8Array.of(10, 0, 1, 97, 2, 0, 1, 120, 1, 2, 0);
  assert.deepEqual(parse(java).root, leaf("a", 10, [leaf("x", 2, 258)]));
});

test("damaged nbt is refused", () => {
  const raw = write({ root: sample(), little: false, version: null });
  for (let n = 0; n < raw.length; n++) assert.throws(() => parse(raw.subarray(0, n)), `cut at ${n}`);
  assert.throws(() => parse(Uint8Array.of(...raw, 0)));
  assert.throws(() => parse(Uint8Array.of(10, 0, 0, 9, 0, 0, 10, 127, 255, 255, 255)));
  const deep = new Uint8Array(4000).fill(9);
  assert.throws(() => parse(deep));
});

test("typed values must fit their type", () => {
  assert.equal(read(1, "127"), 127);
  assert.equal(read(1, "128"), null);
  assert.equal(read(3, "1.5"), null);
  assert.equal(read(4, "9223372036854775807"), 9223372036854775807n);
  assert.equal(read(4, "9223372036854775808"), null);
  assert.equal(read(6, "0,5"), 0.5);
  assert.equal(read(5, ""), null);
  assert.equal(read(5, "1e99"), null);
  assert.equal(read(8, "x".repeat(65536)), null);
  assert.deepEqual(read(11, "1, -2"), Int32Array.of(1, -2));
  assert.equal(read(7, "1, 300"), null);
  for (const n of sample().value as Node[]) if (n.type !== 9) assert.deepEqual(read(n.type, show(n)), n.value, n.name);
  assert.equal(show(leaf("", 5, Math.fround(0.1))), "0.1");
  assert.equal(snbt(leaf("", 10, [leaf("a b", 1, 1), leaf("s", 8, 'say "hi"'), leaf("u", 11, Int32Array.of(1, 2))])), '{"a b":1b,s:"say \\"hi\\"",u:[I;1,2]}');
});

test("a file is told by its bytes", async () => {
  const raw = write({ root: sample(), little: false, version: null });
  const dat = await look("level.dat", await pack(raw));
  assert.ok(dat.kind === "nbt" && dat.packed && dat.exact);
  assert.equal((await look("servers.dat", raw)).kind, "nbt");
  assert.deepEqual(await look("2026-01-01-1.log.gz", await pack(new TextEncoder().encode("hello"))), { kind: "text", text: "hello", packed: true });
  assert.equal((await look("notes.dat", new TextEncoder().encode("hello"))).kind, "text");
  assert.equal((await look("a.png", Uint8Array.of(0x89, 0x50, 0x4e, 0x47, 0))).kind, "image");
  assert.equal((await look("x.bin", Uint8Array.of(1, 0, 2))).kind, "other");
  assert.equal((await look("x.gz", Uint8Array.of(0x1f, 0x8b, 9, 9))).kind, "other");
  assert.equal((await look("x.jar", Uint8Array.of(0x50, 0x4b, 3, 4))).kind, "other");
});

test("a command's own words say what comes next", () => {
  const of = (text: string, before: string) => next([{ text }], before);
  assert.deepEqual(of("time (add|query|set)", "time").words, ["add", "query", "set"]);
  assert.deepEqual(of("gamemode <gamemode> [<target>]", "gamemode"), { words: [], hints: ["gamemode"], alias: "" });
  assert.deepEqual(of("gamemode creative [<target>]", "gamemode creative").hints, ["target"]);
  assert.deepEqual(of("tp -> teleport", "tp").alias, "teleport");
  assert.deepEqual(of("execute run ...", "execute run"), { words: [], hints: [], alias: "" });
  assert.deepEqual(of("fly [on|off] <player>", "fly").words, ["on", "off"]);
  assert.deepEqual(of("give (<item>|all) <n>", "give"), { words: ["all"], hints: ["item"], alias: "" });
  assert.deepEqual(of("banlist (ips|players)", "ban"), { words: [], hints: [], alias: "" });
  const two = [{ text: "advancement grant <targets>" }, { text: "advancement revoke <targets>" }];
  assert.deepEqual(next(two, "advancement").words, ["grant", "revoke"]);
});

test("players are those who joined and did not leave", () => {
  const at = "[12:00:00] [Server thread/INFO]: ";
  assert.deepEqual(online([at + "Steve joined the game", at + "Alex joined the game", at + "Steve left the game", at + "<Alex> Bob joined the game"]), ["Alex"]);
  assert.deepEqual(known("targets", ["Alex"]), ["Alex", "@a", "@p", "@r"]);
  assert.deepEqual(known("item", ["Alex"]), []);
});

test("files are ordered with folders first", () => {
  const e = (name: string, size: number, mtime: number, dir = false): Entry => ({ name, size, mtime, dir });
  const list = [e("b10.log", 5, 3), e("world", 0, 1, true), e("b9.log", 5, 9), e("mods", 0, 2, true), e("a.log", 7, 1)];
  const names = (text: string) => sorted(list, fromText(text)).map((x) => x.name);
  assert.deepEqual(names("name"), ["mods", "world", "a.log", "b9.log", "b10.log"]);
  assert.deepEqual(names("name-down"), ["world", "mods", "b10.log", "b9.log", "a.log"]);
  assert.deepEqual(names("size-down"), ["mods", "world", "a.log", "b9.log", "b10.log"]);
  assert.deepEqual(names("mtime-down"), ["mods", "world", "b9.log", "b10.log", "a.log"]);
  assert.equal(list[0].name, "b10.log", "the list itself is left alone");
  assert.deepEqual(fromText("nonsense"), { by: "name", down: false });
  assert.equal(asText(turn(fromText("name"), "size")), "size-down");
  assert.equal(asText(turn(fromText("size-down"), "size")), "size");
});

test("names and addresses in the console", () => {
  const cut = (s: string) => bits(s).map((b) => (b.player ? `[${b.text}]` : b.href ? `(${b.text})` : b.text)).join("|");
  assert.equal(cut("<Budi> see https://a.example/x?y=1, ok"), "<|[Budi]|> see |(https://a.example/x?y=1)|, ok");
  assert.equal(cut("[Not Secure] <Budi> Budi"), "[Not Secure] <|[Budi]|> Budi");
  assert.equal(cut("Sari_01 left the game"), "[Sari_01]| left the game");
  assert.equal(cut("Player connected: Budi Santoso, xuid: 1"), "Player connected: |[Budi Santoso]|, xuid: 1");
  assert.equal(cut("Player connected: Player, xuid: 1"), "Player connected: |[Player]|, xuid: 1");
  assert.equal(cut("Budi[/1.2.3.4:5] logged in with entity id 9"), "[Budi]|[/1.2.3.4:5] logged in with entity id 9");
  assert.equal(cut("javascript:alert(1) http://"), "javascript:alert(1) http://");
  assert.equal(cut(""), "");
});

test("player names in commands", () => {
  assert.equal(typed("Budi", false), "Budi");
  assert.equal(typed("[Admin] Sari", false), "Sari");
  assert.equal(typed(".Bedrock_User", false), ".Bedrock_User");
  assert.equal(typed("Budi Santoso", true), '"Budi Santoso"');
  for (const s of ["@a", "a;b", 'x"', "a\nstop", ""]) {
    assert.equal(typed(s, true), "", s);
    if (s !== "a\nstop") assert.equal(typed(s, false), "", s);
  }
});

test("changelogs as plain text", () => {
  assert.deepEqual(notes("## New ##\n\n- **fast** `x`\n* see [this](https://a) ![i](b)\n---\nsnake_case *and* 2 * 3\n<player> \\#1"), [
    { kind: "head", text: "New" },
    { kind: "item", text: "fast x" },
    { kind: "item", text: "see this" },
    { kind: "text", text: "snake_case and 2 * 3" },
    { kind: "text", text: "<player> #1" },
  ]);
});

test("addresses in a mod's description", () => {
  const page = "https://www.curseforge.com/minecraft/mc-mods/a";
  assert.equal(outside("https://a.example/x", page), "https://a.example/x");
  assert.equal(outside("/minecraft/b", page), "https://www.curseforge.com/minecraft/b");
  assert.equal(outside("/linkout?remoteUrl=https%253a%252f%252fa.example%252fx", page), "https://a.example/x");
  for (const s of ["", "#top", "javascript:alert(1)", " javascript:alert(1)", "java\nscript:alert(1)", "data:text/html,x", "/linkout?remoteUrl=javascript%253aalert(1)", "http://"]) assert.equal(outside(s, page), "", s);
  assert.equal(picture("https://cdn.modrinth.com/a.png", page), "https://cdn.modrinth.com/a.png");
  assert.equal(picture("http://i.imgur.com/a.png", page), "/api/picture?url=https%3A%2F%2Fi.imgur.com%2Fa.png");
  assert.equal(picture("https://cdn.modrinth.com:1/a.png", page), "/api/picture?url=https%3A%2F%2Fcdn.modrinth.com%3A1%2Fa.png");
  assert.equal(picture("data:image/svg+xml,x", page), "");
  assert.equal(video("https://www.youtube-nocookie.com/embed/abc_DEF-123?x"), "https://www.youtube.com/watch?v=abc_DEF-123");
  assert.equal(video("https://evil.example/embed/abcdef"), "");
});

test("addresses are hidden before a log is shared", () => {
  const r = ready("ani[/93.184.216.34:51234] logged in\n[12:34:56] [Server thread/INFO]: on 0.0.0.0:25565, 127.0.0.1 and 1.21.1\nForge 47.2.0, build 14.23.5.2860, com.a.Foo::bar\n[/[2001:db8:0:0:0:0:0:1]:5] 2001:db8::1 ::1 fe80::a:b\n\n");
  assert.equal(r.text, "ani[/[IP]:51234] logged in\n[12:34:56] [Server thread/INFO]: on 0.0.0.0:25565, 127.0.0.1 and 1.21.1\nForge 47.2.0, build 14.23.5.2860, com.a.Foo::bar\n[/[[IP]]:5] [IP] ::1 [IP]");
  assert.deepEqual([r.hidden, r.lines, r.cut], [4, 4, false]);
  const long = ready(Array.from({ length: 30_000 }, (_, i) => `line ${i}`).join("\n"));
  assert.deepEqual([long.lines, long.cut, long.text.endsWith("line 29999")], [25_000, true, true]);
  const big = ready(("é".repeat(1000) + "\n").repeat(6000) + "end");
  assert.ok(big.cut && new TextEncoder().encode(big.text).length <= 10 * 2 ** 20 && big.text.endsWith("\nend") && !big.text.includes("\ufffd"));
  assert.equal(ready("\n").lines, 0);
});

test("every language has every text, with the same blanks", () => {
  const dir = new URL("../src/i18n/", import.meta.url);
  const read = (f: string): Record<string, string> => JSON.parse(readFileSync(new URL(f, dir), "utf8"));
  const blanks = (s: string) => [...new Set(s.match(/\{\w+\}/g))].sort().join();
  const en = read("en.json");
  for (const f of readdirSync(dir)) {
    const texts = read(f);
    assert.deepEqual(Object.keys(texts), Object.keys(en), f);
    for (const [k, s] of Object.entries(texts)) {
      assert.ok(s.trim(), `${f} ${k} is empty`);
      assert.equal(blanks(s), blanks(en[k]), `${f} ${k}`);
    }
  }
});

test("what a browser calls itself, for people", () => {
  assert.equal(device("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36"), "Chrome, Windows");
  assert.equal(device("Mozilla/5.0 (Windows NT 10.0) AppleWebKit/537.36 Chrome/140.0 Safari/537.36 Edg/140.0"), "Edge, Windows");
  assert.equal(device("Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605 Version/18.0 Mobile Safari/604.1"), "Safari, iPhone");
  assert.equal(device("Mozilla/5.0 (Linux; Android 15) AppleWebKit/537.36 Chrome/140.0 Mobile Safari/537.36"), "Chrome, Android");
  assert.equal(device("a-script/1.0"), "a-script/1.0");
  assert.equal(device(""), "");
});
