// Summarises Playwright's JSON report as script/test's browser test lines.
//
// Usage: node script/lib/browser-summary.ts <report file> <playwright exit status>
//
// Prints the lines and exits 0 when the browser test is ok, 1 when it FAILED:
// Playwright's exit status is not 0, or the report holds no readable counts.

import { readFileSync } from "node:fs";

export type Summary = {
  lines: string[];
  exitStatus: 0 | 1;
  // Why the report gave no results.
  problem?: string;
};

export function summarise(report: string, playwrightStatus: number): Summary {
  let counts: unknown[];
  try {
    const stats = JSON.parse(report).stats;
    counts = [stats.expected, stats.unexpected, stats.flaky, stats.skipped];
  } catch (err) {
    return noResults(String(err));
  }
  if (!counts.every(Number.isInteger)) {
    return noResults(`counts are not all integers: ${JSON.stringify(counts)}`);
  }
  const [passed, failed, flaky, skipped] = counts;
  const ok = playwrightStatus === 0;
  return {
    lines: [`browser test: ${ok ? "ok" : "FAILED"} (${passed} passed, ${failed} failed, ${flaky} flaky, ${skipped} skipped)`],
    exitStatus: ok ? 0 : 1,
  };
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
