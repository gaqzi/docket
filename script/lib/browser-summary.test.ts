// Tests of the browser test's summary lines and its budget: over 30 s of
// stats.duration adds a line naming the three slowest tests, over 45 s FAILS.
// Two runs go through the command on a report file, one on each side of what
// fails: within the budget and just over 45 s. Every other case is a row of a
// table on summarise, the rule the command prints. That script/test prints the
// lines and names the browser test as failed is script/test_test.go. The
// durations are data; no clock is read.

import { test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { summarise } from "./browser-summary.ts";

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
function summaryCommand(text: string, playwrightStatus: number) {
  const dir = mkdtempSync(join(tmpdir(), "docket-browser-summary-"));
  try {
    const path = join(dir, "report.json");
    writeFileSync(path, text);
    const command = join(import.meta.dirname, "browser-summary.ts");
    const run = spawnSync(process.execPath, [command, path, String(playwrightStatus)], {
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

const oneFailed = { expected: 3, unexpected: 1, flaky: 0, skipped: 0 };

const budgetCases = [
  {
    name: "a run that rounds down to 30.0 s is within the budget",
    stats: { ...fourPassed, duration: 30049 },
    playwright: 0,
    lines: ["browser test: ok (4 passed, 0 failed, 0 flaky, 0 skipped; 30.0 s)"],
    exitStatus: 0,
  },
  {
    name: "a run that rounds up to 30.1 s is over the budget and still ok",
    stats: { ...fourPassed, duration: 30050 },
    playwright: 0,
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
    lines: ["browser test: FAILED (3 passed, 1 failed, 0 flaky, 0 skipped; 26.1 s)"],
    exitStatus: 1,
  },
  {
    name: "an interrupted run fails though no test in the report did",
    stats: { ...fourPassed, duration: 1000 },
    playwright: 130,
    lines: ["browser test: FAILED (4 passed, 0 failed, 0 flaky, 0 skipped; 1.0 s)"],
    exitStatus: 1,
  },
  {
    name: "a failed run over 30 s also has the over-budget line",
    stats: { ...oneFailed, duration: 33000 },
    playwright: 1,
    lines: [
      "browser test: FAILED (3 passed, 1 failed, 0 flaky, 0 skipped; 33.0 s)",
      `browser test: over budget (33.0 s > 30 s); ${slowestOfFour}`,
    ],
    exitStatus: 1,
  },
];

for (const c of budgetCases) {
  test(c.name, () => {
    const got = summarise(report(c.stats), c.playwright);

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
  { name: "a report that is not JSON gives no results", text: "Error: no tests found" },
  { name: "a report without a duration gives no results", text: report(fourPassed) },
  {
    name: "a test result without a duration gives no results",
    text: report({ ...fourPassed, duration: 26100 }, [{ file: "board.spec.ts", line: 99, results: [undefined] }]),
  },
];

for (const c of noResultsCases) {
  test(c.name, () => {
    const { lines, exitStatus } = summarise(c.text, 0);

    assert.deepEqual({ lines, exitStatus }, { lines: ["browser test: FAILED (no results)"], exitStatus: 1 });
  });
}
