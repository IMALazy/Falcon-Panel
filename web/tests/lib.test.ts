import assert from "node:assert/strict";
import { test } from "node:test";
import { diff, type Row } from "../src/lib/diff.ts";
import { recent, SPAN } from "../src/lib/events.ts";
import { matches } from "../src/lib/filter.ts";
import { found, level, passes, pieces, step } from "../src/lib/logs.ts";

const line = (s: string, k?: "sys" | "cmd", t = 0) => ({ n: 1, t, s, k });

test("log levels", () => {
  assert.equal(level(line("[12:00:00] [main/ERROR]: no")), "error");
  assert.equal(level(line("Caused by: java.lang.Error")), "error");
  assert.equal(level(line("[12:00:00 WARN]: hm")), "warn");
  assert.equal(level(line("say ERROR]", "cmd")), "cmd");
  assert.ok(passes(line("[a/ERROR]"), "warn"));
  assert.ok(!passes(line("[a/WARN]"), "error"));
  assert.ok(!passes(line("starting", "sys"), "warn"));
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
