// Tests of the go test step's summary lines and its budget: over 15 s of wall
// time adds a line naming the three slowest packages, over 30 s FAILS, unless
// the tests passed on a busy machine (a load, as shown, of 1 or more per core),
// which only warns. Runs go through the command for a step of 31.0 s: busy,
// quiet, failed, and with the load and core count empty. Every other case is a
// row of a table on summarise, the rule the command prints; the ways a load
// cannot be read are test/script/browser-summary.test.ts's. That script/test
// times the step, reads the load as it starts, runs the command with go test's
// output, prints its lines and names go test as failed is
// test/script/test_test.go. The times and loads are data; neither a clock nor
// the machine's load is read.

import { test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { join } from "node:path";
import { summarise } from "../../script/lib/go-summary.ts";

// What go test prints for a run of packages, one line each.
function output(...lines: string[]): string {
  return lines.map((line) => `${line}\n`).join("");
}

// Out of order, so that the lines' order is not the answer's.
const threePackages = output(
  "ok  \tdocket/script\t3.000s",
  "ok  \tdocket/internal/server\t9.800s",
  "ok  \tdocket/cmd/docket\t4.100s",
);

const slowestOfThree = "slowest: docket/internal/server 9.8 s, docket/cmd/docket 4.1 s, docket/script 3.0 s";

// Runs the summary command with go test's output on its stdin.
function summaryCommand(text: string, elapsedMs: number, goStatus: number, load: string, cores: string) {
  const command = join(import.meta.dirname, "../../script/lib/go-summary.ts");
  const run = spawnSync(process.execPath, [command, String(elapsedMs), String(goStatus), load, cores], {
    input: text,
    encoding: "utf8",
    timeout: 30_000,
  });
  return { stdout: run.stdout, status: run.status };
}

const commandCases = [
  {
    name: "the command only warns of a passing step over 30 s on a busy machine",
    goStatus: 0,
    load: "33.30",
    cores: "16",
    verdict: "ok",
    ending: "; not failed: load 33.3 > 16, on a 16 core machine",
    exitStatus: 0,
  },
  {
    name: "the command takes a load equal to the core count as busy, so a passing step over 30 s only warns",
    goStatus: 0,
    load: "16.00",
    cores: "16",
    verdict: "ok",
    ending: "; not failed: load 16.0 = 16, on a 16 core machine",
    exitStatus: 0,
  },
  {
    name: "the command fails a passing step over 30 s on a machine that is not busy and names the load",
    goStatus: 0,
    load: "15.90",
    cores: "16",
    verdict: "FAILED",
    ending: "; load 15.9 < 16, on a 16 core machine",
    exitStatus: 1,
  },
  {
    name: "the command fails a failed step over 30 s on a busy machine and names the load",
    goStatus: 1,
    load: "33.30",
    cores: "16",
    verdict: "FAILED",
    ending: "; load 33.3 > 16, on a 16 core machine",
    exitStatus: 1,
  },
  {
    name: "the command fails a passing step over 30 s and names no load when the load cannot be read",
    goStatus: 0,
    load: "",
    cores: "",
    verdict: "FAILED",
    ending: "",
    exitStatus: 1,
  },
];

for (const c of commandCases) {
  test(c.name, () => {
    const got = summaryCommand(threePackages, 31000, c.goStatus, c.load, c.cores);

    assert.deepEqual(got, {
      stdout: `go test: ${c.verdict} (31.0 s)\ngo test: over budget (31.0 s > 30 s); ${slowestOfThree}${c.ending}\n`,
      status: c.exitStatus,
    });
  });
}

const budgetCases = [
  {
    name: "a step that rounds down to 15.0 s is within the budget",
    elapsedMs: 15049,
    goStatus: 0,
    machine: undefined,
    lines: ["go test: ok (15.0 s)"],
    exitStatus: 0,
  },
  {
    name: "a step that rounds up to 15.1 s is over the budget and still ok",
    elapsedMs: 15050,
    goStatus: 0,
    machine: undefined,
    lines: ["go test: ok (15.1 s)", `go test: over budget (15.1 s > 15 s); ${slowestOfThree}`],
    exitStatus: 0,
  },
  {
    name: "a step that rounds down to 30.0 s is still ok",
    elapsedMs: 30049,
    goStatus: 0,
    machine: undefined,
    lines: ["go test: ok (30.0 s)", `go test: over budget (30.0 s > 15 s); ${slowestOfThree}`],
    exitStatus: 0,
  },
  {
    name: "a step that rounds up to 30.1 s fails though every test passed",
    elapsedMs: 30050,
    goStatus: 0,
    machine: undefined,
    lines: ["go test: FAILED (30.1 s)", `go test: over budget (30.1 s > 30 s); ${slowestOfThree}`],
    exitStatus: 1,
  },
  {
    name: "a failed step within the budget has its time only",
    elapsedMs: 4200,
    goStatus: 1,
    machine: undefined,
    lines: ["go test: FAILED (4.2 s)"],
    exitStatus: 1,
  },
  {
    name: "a failed step over 15 s has its time and the over-budget line",
    elapsedMs: 16000,
    goStatus: 1,
    machine: undefined,
    lines: ["go test: FAILED (16.0 s)", `go test: over budget (16.0 s > 15 s); ${slowestOfThree}`],
    exitStatus: 1,
  },
  {
    name: "a step of 30.0 s on a busy machine names no load",
    elapsedMs: 30049,
    goStatus: 0,
    machine: { load: 33.3, cores: 16 },
    lines: ["go test: ok (30.0 s)", `go test: over budget (30.0 s > 15 s); ${slowestOfThree}`],
    exitStatus: 0,
  },
  {
    name: "a step of 30.0 s on a quiet machine names no load",
    elapsedMs: 30049,
    goStatus: 0,
    machine: { load: 0.5, cores: 16 },
    lines: ["go test: ok (30.0 s)", `go test: over budget (30.0 s > 15 s); ${slowestOfThree}`],
    exitStatus: 0,
  },
];

for (const c of budgetCases) {
  test(c.name, () => {
    const got = summarise(threePackages, c.elapsedMs, c.goStatus, c.machine);

    assert.deepEqual(got, { lines: c.lines, exitStatus: c.exitStatus });
  });
}

const slowestCases = [
  {
    name: "the three longest of more packages are named, ties by import path",
    output: output(
      "ok  \tdocket/e\t1.000s",
      "ok  \tdocket/c\t3.000s",
      "ok  \tdocket/d\t5.000s",
      "ok  \tdocket/b\t3.000s",
    ),
    slowest: "docket/d 5.0 s, docket/b 3.0 s, docket/c 3.0 s",
  },
  {
    name: "packages without a time are not named, and fewer than three with one are all named",
    output: output(
      "ok  \tdocket/cached\t(cached)",
      "?   \tdocket/untested\t[no test files]",
      "FAIL\tdocket/broken [setup failed]",
      "ok  \tdocket/script\t3.000s",
    ),
    slowest: "docket/script 3.0 s",
  },
  {
    name: "a failed package and one with its coverage after the time are named",
    output: output(
      "--- FAIL: TestBoard (0.00s)",
      "FAIL",
      "FAIL\tdocket/failed\t0.500s",
      "ok  \tdocket/covered\t9.800s\tcoverage: 80.0% of statements",
      "FAIL",
    ),
    slowest: "docket/covered 9.8 s, docket/failed 0.5 s",
  },
  {
    name: "an indented line of a test's output is not a package",
    output: output("    ok  \tdocket/quoted\t99.000s", "ok  \tdocket/script\t3.000s"),
    slowest: "docket/script 3.0 s",
  },
  {
    name: "a run with every package cached names none",
    output: output("ok  \tdocket/cmd/docket\t(cached)", "ok  \tdocket/script\t(cached)"),
    slowest: "",
  },
];

for (const c of slowestCases) {
  test(c.name, () => {
    const got = summarise(c.output, 16000, 0);

    assert.equal(got.lines[1], `go test: over budget (16.0 s > 15 s); slowest: ${c.slowest}`);
  });
}
