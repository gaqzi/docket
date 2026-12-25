// Summarises Playwright's JSON report as script/test's browser test lines.
//
// Usage: node script/lib/browser-summary.ts <report file> <playwright exit status> <load> <cores>
//
// The first line is the counts and the run's duration, the report's
// stats.duration rounded to the nearest 0.1 s. A run over 30 s adds an
// over-budget line naming the three longest tests, longest first, ties by file
// then line, each by its longest result.
//
// <load> and <cores> are the 1-minute load average, read as the browser tests
// started, and the machine's core count; either one not a number above 0 means
// the load could not be read. The machine is busy when the load, rounded to
// 0.1, is at least <cores>. A run over 45 s only warns when Playwright's exit
// status is 0 and the machine is busy. The over-budget line of a run over 45 s
// ends with a load that was read, rounded to 0.1, and whether it is above, equal
// to or below <cores>.
//
// Prints the lines and exits 0 when the browser test is ok, 1 when it FAILED:
// Playwright's exit status is not 0, the run is over 45 s on a machine that is
// not busy, or the report holds no readable counts and durations: the run's and
// every test result's.

import { readFileSync } from "node:fs";
import { seconds } from "./seconds.ts";

const budgetSeconds = 30;
const failingSeconds = 45;
const slowestNamed = 3;

type Test = { file: string; line: number; ms: number };

type Machine = { load: number; cores: number };

export type Summary = {
  lines: string[];
  exitStatus: 0 | 1;
  // Why the report gave no results.
  problem?: string;
};

export function summarise(report: string, playwrightStatus: number, machine?: Machine): Summary {
  let counts: unknown[];
  let duration: unknown;
  let tests: Test[];
  try {
    const { stats, suites = [] } = JSON.parse(report);
    counts = [stats.expected, stats.unexpected, stats.flaky, stats.skipped];
    duration = stats.duration;
    tests = testsIn(suites);
  } catch (err) {
    return noResults(String(err));
  }
  if (!counts.every(Number.isInteger)) {
    return noResults(`counts are not all integers: ${JSON.stringify(counts)}`);
  }
  if (typeof duration !== "number") {
    return noResults(`duration is not a number: ${JSON.stringify(duration)}`);
  }
  const [passed, failed, flaky, skipped] = counts;
  // The budgets are compared with the duration as shown.
  const shown = seconds(duration);
  const overFailing = Number(shown) > failingSeconds;
  const busy = machine !== undefined && Number(shownLoad(machine.load)) >= machine.cores;
  const ok = playwrightStatus === 0 && (!overFailing || busy);
  const lines = [`browser test: ${ok ? "ok" : "FAILED"} (${passed} passed, ${failed} failed, ${flaky} flaky, ${skipped} skipped; ${shown} s)`];
  if (Number(shown) > budgetSeconds) {
    const limit = overFailing ? failingSeconds : budgetSeconds;
    let loadEnding = "";
    if (overFailing && machine) {
      const load = shownLoad(machine.load);
      const relation = Number(load) > machine.cores ? ">" : Number(load) < machine.cores ? "<" : "=";
      loadEnding = `; ${ok ? "not failed: " : ""}load ${load} ${relation} ${machine.cores}, on a ${machine.cores} core machine`;
    }
    lines.push(`browser test: over budget (${shown} s > ${limit} s); slowest: ${slowest(tests)}${loadEnding}`);
  }
  return { lines, exitStatus: ok ? 0 : 1 };
}

// shownLoad rounds the load to the nearest 0.1, a half upwards.
function shownLoad(load: number): string {
  return (Math.round(load * 10) / 10).toFixed(1);
}

// testsIn lists the tests of the suites and the suites nested in them, each
// with its longest result.
function testsIn(suites: any[]): Test[] {
  return suites.flatMap((suite) => [
    ...(suite.specs ?? []).flatMap((spec: any) =>
      spec.tests.map((test: any) => ({
        file: spec.file,
        line: spec.line,
        ms: Math.max(0, ...test.results.map((result: any) => resultMs(result, spec))),
      })),
    ),
    ...testsIn(suite.suites ?? []),
  ]);
}

// resultMs throws when a result of the spec's test has no numeric duration.
function resultMs(result: any, spec: any): number {
  if (typeof result.duration !== "number") {
    throw new Error(`${spec.file}:${spec.line}: result duration is not a number: ${JSON.stringify(result.duration)}`);
  }
  return result.duration;
}

function slowest(tests: Test[]): string {
  return tests
    .toSorted((a, b) => b.ms - a.ms || a.file.localeCompare(b.file) || a.line - b.line)
    .slice(0, slowestNamed)
    .map((test) => `${test.file}:${test.line} ${seconds(test.ms)} s`)
    .join(", ");
}

function noResults(problem: string): Summary {
  return { lines: ["browser test: FAILED (no results)"], exitStatus: 1, problem };
}

// readReport returns "", which holds no results, when the file cannot be read.
function readReport(path: string): string {
  try {
    return readFileSync(path, "utf8");
  } catch (err) {
    console.error(`browser-summary: read report ${path}: ${err}`);
    return "";
  }
}

// machineFrom returns undefined when the load or the core count is not a number
// above 0.
function machineFrom(loadArg?: string, coresArg?: string): Machine | undefined {
  const load = Number(loadArg);
  const cores = Number(coresArg);
  return load > 0 && cores > 0 ? { load, cores } : undefined;
}

function main([path, playwrightStatus, load, cores]: string[]): void {
  const summary = summarise(readReport(path), Number(playwrightStatus), machineFrom(load, cores));
  if (summary.problem) {
    console.error(`browser-summary: report ${path}: ${summary.problem}`);
  }
  console.log(summary.lines.join("\n"));
  process.exitCode = summary.exitStatus;
}

if (import.meta.main) {
  main(process.argv.slice(2));
}
