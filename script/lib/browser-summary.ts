// Summarises Playwright's JSON report as script/test's browser test lines.
//
// Usage: node script/lib/browser-summary.ts <report file> <playwright exit status>
//
// The first line is the counts and the run's duration, the report's
// stats.duration rounded to the nearest 0.1 s. A run over 30 s adds an
// over-budget line naming the three longest tests, longest first, ties by file
// then line, each by its longest result.
//
// Prints the lines and exits 0 when the browser test is ok, 1 when it FAILED:
// Playwright's exit status is not 0, the run is over 45 s, or the report holds
// no readable counts and durations: the run's and every test result's.

import { readFileSync } from "node:fs";

const budgetSeconds = 30;
const failingSeconds = 45;
const slowestNamed = 3;

type Test = { file: string; line: number; ms: number };

export type Summary = {
  lines: string[];
  exitStatus: 0 | 1;
  // Why the report gave no results.
  problem?: string;
};

export function summarise(report: string, playwrightStatus: number): Summary {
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
  const ok = playwrightStatus === 0 && Number(shown) <= failingSeconds;
  const lines = [`browser test: ${ok ? "ok" : "FAILED"} (${passed} passed, ${failed} failed, ${flaky} flaky, ${skipped} skipped; ${shown} s)`];
  if (Number(shown) > budgetSeconds) {
    const limit = Number(shown) > failingSeconds ? failingSeconds : budgetSeconds;
    lines.push(`browser test: over budget (${shown} s > ${limit} s); slowest: ${slowest(tests)}`);
  }
  return { lines, exitStatus: ok ? 0 : 1 };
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

// seconds rounds ms to the nearest 0.1 s, a half upwards.
function seconds(ms: number): string {
  return (Math.round(ms / 100) / 10).toFixed(1);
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

function main([path, playwrightStatus]: string[]): void {
  const summary = summarise(readReport(path), Number(playwrightStatus));
  if (summary.problem) {
    console.error(`browser-summary: report ${path}: ${summary.problem}`);
  }
  console.log(summary.lines.join("\n"));
  process.exitCode = summary.exitStatus;
}

if (import.meta.main) {
  main(process.argv.slice(2));
}
