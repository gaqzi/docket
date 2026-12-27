// Tests of the browser test's summary lines and its budget: over 30 s of
// stats.duration adds a line naming the three slowest tests, over 45 s FAILS,
// unless the tests passed on a busy machine (a load, as shown, of 1 or more per
// core), which only warns. Runs go through the command on a report file for one
// within the budget, one just over 45 s, one on a busy machine, each way the
// load and core count given to it cannot be read, and one of 45.0 s where both
// are empty. Every other case is a row of a table on summarise, the rule the
// command prints. That script/test reads the load as the browser tests start,
// prints the lines and names the browser test as failed is test/script/test_test.go.
// The durations and loads are data; neither a clock nor the machine's load is
// read.

import { test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { summarise } from "../../script/lib/browser-summary.ts";

// A test of the run: its spec file relative to e2e/, its line, each result's
// duration in ms (more than one when it was retried), and the describe blocks
// around it.
// A duration of undefined is left out of the report.
type Spec = { file: string; line: number; results: (number | undefined)[]; describe?: string[] };

type Suite = { title: string; file: string; specs: object[]; suites: Suite[] };

const fourSpecs: Spec[] = [
  { file: "board.spec.ts", line: 99, results: [5116] },
  { file: "lanes.spec.ts", line: 20, results: [141] },
  { file: "work.spec.ts", line: 129, results: [3535], describe: ["the Work section", "a unit's line"] },
  { file: "work.spec.ts", line: 469, results: [3939] },
];

const fourPassed = { expected: 4, unexpected: 0, flaky: 0, skipped: 0 };

// A report shaped as Playwright's JSON reporter writes it: one suite per spec
// file, a nested suite per describe block, and stats.duration for the run.
function report(stats: object, specs: Spec[] = fourSpecs): string {
  const files: Suite[] = [];
  const child = (suites: Suite[], title: string, file: string): Suite => {
    let suite = suites.find((s) => s.title === title);
    if (!suite) {
      suite = { title, file, specs: [], suites: [] };
      suites.push(suite);
    }
    return suite;
  };
  for (const { file, line, results, describe = [] } of specs) {
    let suite = child(files, file, file);
    for (const title of describe) suite = child(suite.suites, title, file);
    suite.specs.push({
      title: `line ${line}`,
      file,
      line,
      tests: [{ results: results.map((duration, retry) => ({ duration, retry })) }],
    });
  }
  return JSON.stringify({ suites: files, errors: [], stats });
}

// Runs the summary command on a file holding text.
function summaryCommand(text: string, playwrightStatus: number, ...machine: string[]) {
  const dir = mkdtempSync(join(tmpdir(), "docket-browser-summary-"));
  try {
    const path = join(dir, "report.json");
    writeFileSync(path, text);
    const command = join(import.meta.dirname, "../../script/lib/browser-summary.ts");
    const run = spawnSync(process.execPath, [command, path, String(playwrightStatus), ...machine], {
      encoding: "utf8",
      timeout: 30_000,
    });
    return { stdout: run.stdout, status: run.status };
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

const slowestOfFour = "slowest: board.spec.ts:99 5.1 s, work.spec.ts:469 3.9 s, work.spec.ts:129 3.5 s";

test("the command prints only the counts and duration of a run within the budget", () => {
  const got = summaryCommand(report({ ...fourPassed, duration: 26100 }), 0);

  assert.deepEqual(got, {
    stdout: "browser test: ok (4 passed, 0 failed, 0 flaky, 0 skipped; 26.1 s)\n",
    status: 0,
  });
});

test("the command fails a passing run over 45 s and names the slowest tests", () => {
  const got = summaryCommand(report({ ...fourPassed, duration: 45050 }), 0);

  assert.deepEqual(got, {
    stdout:
      "browser test: FAILED (4 passed, 0 failed, 0 flaky, 0 skipped; 45.1 s)\n" +
      `browser test: over budget (45.1 s > 45 s); ${slowestOfFour}\n`,
    status: 1,
  });
});

test("the command only warns of a passing run over 45 s on the busy machine it is given", () => {
  const got = summaryCommand(report({ ...fourPassed, duration: 47200 }), 0, "33.30", "16");

  assert.deepEqual(got, {
    stdout:
      "browser test: ok (4 passed, 0 failed, 0 flaky, 0 skipped; 47.2 s)\n" +
      `browser test: over budget (47.2 s > 45 s); ${slowestOfFour}; not failed: load 33.3 > 16, on a 16 core machine\n`,
    status: 0,
  });
});

const unreadableLoadCases = [
  { name: "a load of 0", machine: ["0", "16"] },
  { name: "a core count of 0", machine: ["33.30", "0"] },
  { name: "a load that is not a number", machine: ["high", "16"] },
  { name: "a core count that is not a number", machine: ["33.30", "many"] },
  { name: "an empty load and core count", machine: ["", ""] },
  { name: "a load without a core count", machine: ["33.30"] },
];

for (const c of unreadableLoadCases) {
  test(`${c.name} counts as unreadable, so a run over 45 s fails and names no load`, () => {
    const got = summaryCommand(report({ ...fourPassed, duration: 47200 }), 0, ...c.machine);

    assert.deepEqual(got, {
      stdout:
        "browser test: FAILED (4 passed, 0 failed, 0 flaky, 0 skipped; 47.2 s)\n" +
        `browser test: over budget (47.2 s > 45 s); ${slowestOfFour}\n`,
      status: 1,
    });
  });
}

test("an empty load and core count, as script/test passes when its load command fails, do not fail a run of 45.0 s", () => {
  const got = summaryCommand(report({ ...fourPassed, duration: 45000 }), 0, "", "");

  assert.deepEqual(got, {
    stdout:
      "browser test: ok (4 passed, 0 failed, 0 flaky, 0 skipped; 45.0 s)\n" +
      `browser test: over budget (45.0 s > 30 s); ${slowestOfFour}\n`,
    status: 0,
  });
});

const oneFailed = { expected: 3, unexpected: 1, flaky: 0, skipped: 0 };
const busy = { load: 33.3, cores: 16 };

const budgetCases = [
  {
    name: "a run that rounds down to 30.0 s is within the budget",
    stats: { ...fourPassed, duration: 30049 },
    playwright: 0,
    machine: undefined,
    lines: ["browser test: ok (4 passed, 0 failed, 0 flaky, 0 skipped; 30.0 s)"],
    exitStatus: 0,
  },
  {
    name: "a run that rounds up to 30.1 s is over the budget and still ok",
    stats: { ...fourPassed, duration: 30050 },
    playwright: 0,
    machine: undefined,
    lines: [
      "browser test: ok (4 passed, 0 failed, 0 flaky, 0 skipped; 30.1 s)",
      `browser test: over budget (30.1 s > 30 s); ${slowestOfFour}`,
    ],
    exitStatus: 0,
  },
  {
    name: "a run that rounds down to 45.0 s is still ok",
    stats: { ...fourPassed, duration: 45049 },
    playwright: 0,
    machine: undefined,
    lines: [
      "browser test: ok (4 passed, 0 failed, 0 flaky, 0 skipped; 45.0 s)",
      `browser test: over budget (45.0 s > 30 s); ${slowestOfFour}`,
    ],
    exitStatus: 0,
  },
  {
    name: "a run of 47.2 s fails and says why",
    stats: { ...fourPassed, duration: 47200 },
    playwright: 0,
    machine: undefined,
    lines: [
      "browser test: FAILED (4 passed, 0 failed, 0 flaky, 0 skipped; 47.2 s)",
      `browser test: over budget (47.2 s > 45 s); ${slowestOfFour}`,
    ],
    exitStatus: 1,
  },
  {
    name: "a failed run within the budget has its duration only",
    stats: { ...oneFailed, duration: 26100 },
    playwright: 1,
    machine: undefined,
    lines: ["browser test: FAILED (3 passed, 1 failed, 0 flaky, 0 skipped; 26.1 s)"],
    exitStatus: 1,
  },
  {
    name: "an interrupted run fails though no test in the report did",
    stats: { ...fourPassed, duration: 1000 },
    playwright: 130,
    machine: undefined,
    lines: ["browser test: FAILED (4 passed, 0 failed, 0 flaky, 0 skipped; 1.0 s)"],
    exitStatus: 1,
  },
  {
    name: "a failed run over 30 s also has the over-budget line",
    stats: { ...oneFailed, duration: 33000 },
    playwright: 1,
    machine: undefined,
    lines: [
      "browser test: FAILED (3 passed, 1 failed, 0 flaky, 0 skipped; 33.0 s)",
      `browser test: over budget (33.0 s > 30 s); ${slowestOfFour}`,
    ],
    exitStatus: 1,
  },
  {
    name: "a load equal to the core count is busy, so a passing run over 45 s only warns",
    stats: { ...fourPassed, duration: 47200 },
    playwright: 0,
    machine: { load: 16, cores: 16 },
    lines: [
      "browser test: ok (4 passed, 0 failed, 0 flaky, 0 skipped; 47.2 s)",
      `browser test: over budget (47.2 s > 45 s); ${slowestOfFour}; not failed: load 16.0 = 16, on a 16 core machine`,
    ],
    exitStatus: 0,
  },
  {
    name: "a load that rounds up to the core count is busy",
    stats: { ...fourPassed, duration: 47200 },
    playwright: 0,
    machine: { load: 15.95, cores: 16 },
    lines: [
      "browser test: ok (4 passed, 0 failed, 0 flaky, 0 skipped; 47.2 s)",
      `browser test: over budget (47.2 s > 45 s); ${slowestOfFour}; not failed: load 16.0 = 16, on a 16 core machine`,
    ],
    exitStatus: 0,
  },
  {
    name: "a load that rounds down below the core count is not busy, so the run fails and names it",
    stats: { ...fourPassed, duration: 47200 },
    playwright: 0,
    machine: { load: 15.94, cores: 16 },
    lines: [
      "browser test: FAILED (4 passed, 0 failed, 0 flaky, 0 skipped; 47.2 s)",
      `browser test: over budget (47.2 s > 45 s); ${slowestOfFour}; load 15.9 < 16, on a 16 core machine`,
    ],
    exitStatus: 1,
  },
  {
    name: "the load is held against the machine's own core count",
    stats: { ...fourPassed, duration: 47200 },
    playwright: 0,
    machine: { load: 8, cores: 8 },
    lines: [
      "browser test: ok (4 passed, 0 failed, 0 flaky, 0 skipped; 47.2 s)",
      `browser test: over budget (47.2 s > 45 s); ${slowestOfFour}; not failed: load 8.0 = 8, on a 8 core machine`,
    ],
    exitStatus: 0,
  },
  {
    name: "a failed test fails a run over 45 s on a busy machine",
    stats: { ...oneFailed, duration: 47200 },
    playwright: 1,
    machine: busy,
    lines: [
      "browser test: FAILED (3 passed, 1 failed, 0 flaky, 0 skipped; 47.2 s)",
      `browser test: over budget (47.2 s > 45 s); ${slowestOfFour}; load 33.3 > 16, on a 16 core machine`,
    ],
    exitStatus: 1,
  },
  {
    name: "an interrupted run over 45 s fails on a busy machine though no test in the report did",
    stats: { ...fourPassed, duration: 47200 },
    playwright: 130,
    machine: busy,
    lines: [
      "browser test: FAILED (4 passed, 0 failed, 0 flaky, 0 skipped; 47.2 s)",
      `browser test: over budget (47.2 s > 45 s); ${slowestOfFour}; load 33.3 > 16, on a 16 core machine`,
    ],
    exitStatus: 1,
  },
  {
    name: "a run of 45.0 s on a busy machine names no load",
    stats: { ...fourPassed, duration: 45049 },
    playwright: 0,
    machine: busy,
    lines: [
      "browser test: ok (4 passed, 0 failed, 0 flaky, 0 skipped; 45.0 s)",
      `browser test: over budget (45.0 s > 30 s); ${slowestOfFour}`,
    ],
    exitStatus: 0,
  },
  {
    name: "a run of 45.0 s on a quiet machine names no load",
    stats: { ...fourPassed, duration: 45049 },
    playwright: 0,
    machine: { load: 0.5, cores: 16 },
    lines: [
      "browser test: ok (4 passed, 0 failed, 0 flaky, 0 skipped; 45.0 s)",
      `browser test: over budget (45.0 s > 30 s); ${slowestOfFour}`,
    ],
    exitStatus: 0,
  },
];

for (const c of budgetCases) {
  test(c.name, () => {
    const got = summarise(report(c.stats), c.playwright, c.machine);

    assert.deepEqual(got, { lines: c.lines, exitStatus: c.exitStatus });
  });
}

const slowestCases: { name: string; specs: Spec[]; slowest: string }[] = [
  {
    name: "tests of the same duration are named by file, then by line number",
    specs: [
      { file: "work.spec.ts", line: 129, results: [3000] },
      { file: "work.spec.ts", line: 99, results: [3000] },
      { file: "lanes.spec.ts", line: 5, results: [1000] },
      { file: "work.spec.ts", line: 20, results: [4000] },
      { file: "board.spec.ts", line: 300, results: [3000] },
    ],
    slowest: "work.spec.ts:20 4.0 s, board.spec.ts:300 3.0 s, work.spec.ts:99 3.0 s",
  },
  {
    name: "a retried test counts its longest result",
    specs: [
      { file: "board.spec.ts", line: 99, results: [2000, 6000, 1500] },
      { file: "lanes.spec.ts", line: 20, results: [7000] },
      { file: "work.spec.ts", line: 129, results: [5000] },
    ],
    slowest: "lanes.spec.ts:20 7.0 s, board.spec.ts:99 6.0 s, work.spec.ts:129 5.0 s",
  },
  {
    name: "a run of fewer than three tests names them all",
    specs: [
      { file: "lanes.spec.ts", line: 20, results: [141] },
      { file: "board.spec.ts", line: 99, results: [5116] },
    ],
    slowest: "board.spec.ts:99 5.1 s, lanes.spec.ts:20 0.1 s",
  },
  {
    name: "a test that never ran counts no time",
    specs: [
      { file: "board.spec.ts", line: 99, results: [5116] },
      { file: "lanes.spec.ts", line: 20, results: [] },
    ],
    slowest: "board.spec.ts:99 5.1 s, lanes.spec.ts:20 0.0 s",
  },
];

for (const c of slowestCases) {
  test(c.name, () => {
    const text = report({ ...fourPassed, duration: 31000 }, c.specs);

    const got = summarise(text, 0);

    assert.equal(got.lines[1], `browser test: over budget (31.0 s > 30 s); slowest: ${c.slowest}`);
  });
}

const noResultsCases = [
  { name: "a report that is not JSON gives no results", text: "Error: no tests found", machine: undefined },
  { name: "a report without a duration gives no results", text: report(fourPassed), machine: undefined },
  {
    name: "a test result without a duration gives no results",
    text: report({ ...fourPassed, duration: 26100 }, [{ file: "board.spec.ts", line: 99, results: [undefined] }]),
    machine: undefined,
  },
  { name: "a busy machine does not excuse a report that cannot be read", text: "", machine: busy },
];

for (const c of noResultsCases) {
  test(c.name, () => {
    const { lines, exitStatus } = summarise(c.text, 0, c.machine);

    assert.deepEqual({ lines, exitStatus }, { lines: ["browser test: FAILED (no results)"], exitStatus: 1 });
  });
}
