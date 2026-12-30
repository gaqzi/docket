// Refuses a browser test that reads the page once or waits a fixed time: every
// .ts file under e2e, but this one, may use these only as often as
// old-waits.txt lists. It reads text and parses nothing, so a use in a comment
// or a string counts too. The last test checks the tree as it is; the others
// check the check.

import { test, type TestContext } from "node:test";
import assert from "node:assert/strict";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";

const listName = "e2e/helpers/old-waits.txt";
const ownName = "e2e/helpers/waits.test.ts";

const help: Record<string, string> = {
  "read-once":
    ": read it until it is right, with expect.poll(() => ...); give the answer of something the test did a name first",
  "fixed-wait":
    ': wait for what happens; where the time is what the test proves, write "// wait on purpose: <why>" on the line above',
};

// What stands inside the bracket that opens at open, or all that follows it when
// it is never closed.
function inBrackets(text: string, open: number): string {
  let depth = 0;
  for (let at = open; at < text.length; at++) {
    if (text[at] === "(") depth++;
    if (text[at] === ")" && --depth === 0) return text.slice(open + 1, at);
  }
  return text.slice(open + 1);
}

// The expects that await before any arrow inside their brackets.
function readOnceUses(text: string): number {
  return [...text.matchAll(/\bexpect(\.soft)?\(/g)]
    .map((found) => inBrackets(text, found.index + found[0].length - 1))
    .filter((inside) => /\bawait\b/.test(inside.split("=>")[0])).length;
}

// Whether the line above the one at is on is a comment that says why it waits.
function onPurpose(text: string, at: number): boolean {
  const above = text.slice(0, at).split("\n").at(-2) ?? "";
  return /^\s*\/\/ wait on purpose: .*\S/.test(above);
}

// The calls of waitForTimeout and the awaited promises of a timer, without
// those that say why they wait.
function fixedWaitUses(text: string): number {
  const calls = [...text.matchAll(/\bwaitForTimeout\(/g)];
  // The type, as in new Promise<void>, may itself hold brackets.
  const timers = [...text.matchAll(/\bawait\s+new\s+Promise\s*(<[\s\S]*?>)?\(/g)].filter((found) =>
    /\bsetTimeout\(/.test(inBrackets(text, found.index + found[0].length - 1)),
  );
  return [...calls, ...timers].filter((found) => !onPurpose(text, found.index)).length;
}

const counters = { "read-once": readOnceUses, "fixed-wait": fixedWaitUses };

// How many uses the tree at root has, by "file kind".
function usesIn(root: string): Map<string, number> {
  const uses = new Map<string, number>();
  for (const name of readdirSync(join(root, "e2e"), { recursive: true, encoding: "utf8" })) {
    const file = `e2e/${name}`;
    if (!name.endsWith(".ts") || file === ownName) continue;
    const text = readFileSync(join(root, file), "utf8");
    for (const [kind, count] of Object.entries(counters)) {
      const has = count(text);
      if (has > 0) uses.set(`${file} ${kind}`, has);
    }
  }
  return uses;
}

// How many uses the list allows, by "file kind", and what is wrong with its
// lines.
function readList(list: string) {
  const allowed = new Map<string, number>();
  const complaints: string[] = [];
  for (const line of list.trimEnd().split("\n")) {
    if (line.startsWith("#")) continue;
    const [, count, file, kind] = /^([1-9]\d*) (\S+) (read-once|fixed-wait)$/.exec(line) ?? [];
    const key = `${file} ${kind}`;
    if (count === undefined) {
      complaints.push(`${listName}: not a number of 1 or more, a file and read-once or fixed-wait: "${line}"`);
    } else if (allowed.has(key)) {
      complaints.push(`${listName}: a second line for the same file and kind: "${line}"`);
    } else {
      allowed.set(key, Number(count));
    }
  }
  return { allowed, complaints };
}

// What the tree at root is told of: what is wrong with the list's lines, then
// where its uses and the list differ.
function check(root: string): string[] {
  if (!existsSync(join(root, listName))) return [`${listName} is missing`];
  const { allowed, complaints } = readList(readFileSync(join(root, listName), "utf8"));
  const found = usesIn(root);
  // Sorting "file kind" sorts by file and then kind, as no path holds a space.
  for (const key of [...new Set([...found.keys(), ...allowed.keys()])].sort()) {
    const [file, kind] = key.split(" ");
    const has = found.get(key) ?? 0;
    const may = allowed.get(key) ?? 0;
    if (has > may) complaints.push(`${file}: ${has} ${kind}, ${may} allowed${help[kind]}`);
    if (has < may) complaints.push(`${listName} allows ${file} ${may} ${kind}, and it has ${has}: correct the list`);
  }
  return complaints;
}

// A tree of its own holding the files, and the list unless it is left out.
function tree(t: TestContext, files: Record<string, string>, list?: string): string {
  const root = mkdtempSync(join(tmpdir(), "docket-waits-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  if (list !== undefined) files = { ...files, [listName]: list };
  for (const [name, text] of Object.entries(files)) {
    mkdirSync(dirname(join(root, name)), { recursive: true });
    writeFileSync(join(root, name), text);
  }
  return root;
}

const readOnceHelp =
  ": read it until it is right, with expect.poll(() => ...); give the answer of something the test did a name first";

const oneInBar = "1 e2e/page/bar.spec.ts read-once\n";
const read = "expect(await place()).toBe(1);\n";

test("a listed file with more uses than listed is told of", (t) => {
  const root = tree(t, { "e2e/page/bar.spec.ts": read + read }, oneInBar);

  assert.deepEqual(check(root), ["e2e/page/bar.spec.ts: 2 read-once, 1 allowed" + readOnceHelp]);
});

test("a listed file with no more uses than listed is taken", (t) => {
  const root = tree(t, { "e2e/page/bar.spec.ts": read }, oneInBar);

  assert.deepEqual(check(root), []);
});

test("a listed file with fewer uses than listed is told of", (t) => {
  const root = tree(t, { "e2e/page/bar.spec.ts": "" }, oneInBar);

  assert.deepEqual(check(root), [
    "e2e/helpers/old-waits.txt allows e2e/page/bar.spec.ts 1 read-once, and it has 0: correct the list",
  ]);
});

const inLook = "e2e/work/look.spec.ts: 1 read-once, 0 allowed" + readOnceHelp;

test("a use in a file that is not in the list is told of", (t) => {
  const root = tree(t, { "e2e/page/bar.spec.ts": read, "e2e/work/look.spec.ts": read }, oneInBar);

  assert.deepEqual(check(root), [inLook]);
});

test("only .ts files are read", (t) => {
  const root = tree(t, { "e2e/page/bar.spec.ts": read, "e2e/helpers/rex-script.cjs": read }, oneInBar);

  assert.deepEqual(check(root), []);
});

test("the check leaves its own file out", (t) => {
  const root = tree(t, { "e2e/page/bar.spec.ts": read, "e2e/helpers/waits.test.ts": read }, oneInBar);

  assert.deepEqual(check(root), []);
});

// What the check says of a file that is not in the list and holds text.
function ofLook(t: TestContext, text: string): string[] {
  return check(tree(t, { "e2e/page/bar.spec.ts": read, "e2e/work/look.spec.ts": text }, oneInBar));
}

const readOnce: [string, string][] = [
  ["a soft expect", "expect.soft(await place()).toBe(1)"],
  ["an await deeper in", "expect((await place()).top).toBe(1)"],
  ["an await on the next line", "expect(\n  await place(),\n).toBe(1)"],
  ["an await among other arguments", "expect(between(await place(), 1, 2)).toBe(true)"],
  ["two awaits in one expect", "expect((await place()) + (await place())).toBe(2)"],
  ["an await before an arrow", "expect(await page.evaluate(() => 1)).toBe(1)"],
];
for (const [what, text] of readOnce) {
  test(`${what} is one read-once`, (t) => assert.deepEqual(ofLook(t, text), [inLook]));
}

const retried: [string, string][] = [
  ["a toPass block", "await expect(async () => { await step(); }).toPass()"],
  ["a poll with an async read", "await expect.poll(async () => (await place()).top).toBe(1)"],
  ["a poll", "await expect.poll(() => place()).toBe(1)"],
  ["a locator's check", "await expect(card).toBeVisible()"],
  ["an await after the brackets", "expect(first).toBe(await place())"],
  ["a name that begins with await", "expect(awaited.length).toBe(1)"],
  ["another function whose name ends in expect", "unexpect(await place())"],
];
for (const [what, text] of retried) {
  test(`${what} is taken`, (t) => assert.deepEqual(ofLook(t, text), []));
}

const fixedWaitHelp =
  ': wait for what happens; where the time is what the test proves, write "// wait on purpose: <why>" on the line above';

const fixed: [string, string][] = [
  ["waitForTimeout", "await page.waitForTimeout(100)"],
  ["a timer promise", "await new Promise((done) => setTimeout(done, 100))"],
  ["a typed timer promise", "await new Promise<void>((done) => { setTimeout(done, 100); })"],
  ["a timer promise over two lines", "await new Promise((done) =>\n  setTimeout(done, 100),\n)"],
  ["a wait below an empty reason", "// wait on purpose:\nawait page.waitForTimeout(100)"],
  ["a wait below a blank reason", "// wait on purpose:   \nawait page.waitForTimeout(100)"],
  ["a wait two lines below its reason", "// wait on purpose: the worker's 3 s\n\nawait page.waitForTimeout(100)"],
  ["a wait below a line that only ends in a reason", "go(); // wait on purpose: the worker's 3 s\nawait page.waitForTimeout(100)"],
];
for (const [what, text] of fixed) {
  test(`${what} is one fixed-wait`, (t) =>
    assert.deepEqual(ofLook(t, text), ["e2e/work/look.spec.ts: 1 fixed-wait, 0 allowed" + fixedWaitHelp]));
}

const waits: [string, string][] = [
  ["a wait below its reason", "  // wait on purpose: the worker's 3 s\n  await page.waitForTimeout(100)"],
  ["a timer promise below its reason", "// wait on purpose: the worker's 3 s\nawait new Promise((done) => setTimeout(done, 100))"],
  ["a promise with no timer", "await new Promise((done) => (release = done)); setTimeout(go)"],
  ["a timer promise that is not awaited", "return new Promise((done) => setTimeout(done, 100))"],
];
for (const [what, text] of waits) {
  test(`${what} is taken`, (t) => assert.deepEqual(ofLook(t, text), []));
}

test("the list's comment line is no line of the list", (t) => {
  const list = "# Only ever shorter: take a line out when its test is mended, and add none.\n" + oneInBar;

  assert.deepEqual(check(tree(t, { "e2e/page/bar.spec.ts": read }, list)), []);
});

test("complaints are given at once, sorted by file and then kind", (t) => {
  const wait = "await page.waitForTimeout(100);\n";
  const root = tree(
    t,
    { "e2e/work/look.spec.ts": read + wait, "e2e/threads/move.spec.ts": read },
    "1 e2e/page/bar.spec.ts read-once\n",
  );

  assert.deepEqual(check(root), [
    "e2e/helpers/old-waits.txt allows e2e/page/bar.spec.ts 1 read-once, and it has 0: correct the list",
    "e2e/threads/move.spec.ts: 1 read-once, 0 allowed" + readOnceHelp,
    "e2e/work/look.spec.ts: 1 fixed-wait, 0 allowed" + fixedWaitHelp,
    inLook,
  ]);
});

const badLines = [
  "0 e2e/page/bar.spec.ts read-once",
  "one e2e/page/bar.spec.ts read-once",
  "1 e2e/page/bar.spec.ts slow-wait",
  "1 e2e/page/bar.spec.ts",
  "1 e2e/page/bar.spec.ts read-once more",
  "",
];
for (const line of badLines) {
  test(`the list line "${line}" is refused`, (t) => {
    const root = tree(t, {}, `${line}\n# the end\n`);

    assert.deepEqual(check(root), [
      `e2e/helpers/old-waits.txt: not a number of 1 or more, a file and read-once or fixed-wait: "${line}"`,
    ]);
  });
}

test("a bad list line is told of together with what the files are told", (t) => {
  const root = tree(t, { "e2e/page/bar.spec.ts": read + read }, oneInBar + "nonsense\n");

  assert.deepEqual(check(root), [
    'e2e/helpers/old-waits.txt: not a number of 1 or more, a file and read-once or fixed-wait: "nonsense"',
    "e2e/page/bar.spec.ts: 2 read-once, 1 allowed" + readOnceHelp,
  ]);
});

test("a second line for a file and kind is refused", (t) => {
  const root = tree(t, { "e2e/page/bar.spec.ts": read }, oneInBar + "2 e2e/page/bar.spec.ts read-once\n");

  assert.deepEqual(check(root), [
    'e2e/helpers/old-waits.txt: a second line for the same file and kind: "2 e2e/page/bar.spec.ts read-once"',
  ]);
});

test("a missing list is refused", (t) => {
  const root = tree(t, { "e2e/page/bar.spec.ts": read });

  assert.deepEqual(check(root), ["e2e/helpers/old-waits.txt is missing"]);
});

test("no browser test reads once or waits a fixed time but those listed", () => {
  assert.deepEqual(check(join(import.meta.dirname, "../..")), []);
});
