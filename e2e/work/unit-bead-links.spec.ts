// Browser test of a unit's bead id in the Work section. It alone proves that a
// real click on the id goes through `bd show` to the bead panel, through the
// real binary with a stand-in bd on PATH, and stops before the line's toggle.
// Tested elsewhere: a click on the title or the icon is a step of e2e/work/lines.spec.ts's
// line test. The plain-text id of no known prefix and the message each click
// sends are web/tests/Work/WorkSectionViewTest.elm; the lookup's project is
// web/tests/Work/WorkSectionTest.elm.

import { test, expect } from "@playwright/test";
import {
  chmodSync,
  mkdirSync,
  mkdtempSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";

// The stand-in answers `bd config get issue_prefix` from <cwd>/.fixture/prefix
// and `bd show --json -- <id>` from <cwd>/.fixture/<id>.json, or "not found".
const standIn = `#!/bin/sh
if [ "$1" = "config" ] && [ "$2" = "get" ] && [ "$3" = "issue_prefix" ]; then
  cat .fixture/prefix
  exit 0
fi
if [ "$1" = "show" ] && [ "$2" = "--json" ] && [ "$3" = "--" ]; then
  if [ -f ".fixture/$4.json" ]; then
    cat ".fixture/$4.json"
    exit 0
  fi
  echo "Error: no issue found matching \\"$4\\" (not found)" >&2
  exit 1
fi
echo "unexpected bd call: $*" >&2
exit 2
`;

test.describe("a unit's bead id", () => {
  let server: Server;
  let tmp: string;

  test.beforeAll(async () => {
    tmp = mkdtempSync(join(tmpdir(), "docket-bd-"));
    const bin = join(tmp, "bin");
    mkdirSync(bin);
    writeFileSync(join(bin, "bd"), standIn);
    chmodSync(join(bin, "bd"), 0o755);

    server = await startServer([], undefined, {
      PATH: `${bin}:${process.env.PATH}`,
    });
    const docket = join(server.dir, "p", "docket");
    mkdirSync(join(docket, ".fixture"), { recursive: true });
    writeFileSync(join(docket, ".fixture", "prefix"), "dk\n");
    writeFileSync(
      join(docket, ".fixture", "dk-1.json"),
      JSON.stringify([
        {
          id: "dk-1",
          title: "Show every key",
          status: "open",
          description: "Every key the page takes.",
          design: "",
          acceptance_criteria: "",
          notes: "",
        },
      ]),
    );
    writeFileSync(
      join(server.sessions, `${process.pid}.json`),
      JSON.stringify({
        pid: process.pid,
        sessionId: "s-1a2b3c4d5e",
        name: "Docket dispatch",
        cwd: docket,
      }),
    );
    const records = join(docket, ".dispatch/links/work-status");
    mkdirSync(records, { recursive: true });
    writeFileSync(
      join(records, "dk-1"),
      [
        "version: 1",
        `project: ${docket}`,
        "title: Show every key",
        "standing: working",
        "step: building",
        "session: s-1a2b3c4d5e",
        `session pid: ${process.pid}`,
        "",
      ].join("\n"),
    );
  });

  test.afterAll(() => {
    server?.stop();
    rmSync(tmp, { recursive: true, force: true });
  });

  test("clicking a unit's id opens its bead and leaves its details hidden", async ({
    page,
  }) => {
    await page.goto(`${server.url}/work`);
    const unit = page.locator('#work [data-piece="unit"]', {
      has: page.locator('[data-part="id"]', { hasText: /^dk-1$/ }),
    });
    const panel = page.locator('[data-piece="bead-panel"]');
    const id = unit.locator('[data-part="id"] a[data-part="bead-link"]');
    await expect(id).toHaveText("dk-1");

    await id.click();

    await expect(panel).toHaveAttribute("data-state", "shown");
    await expect(panel.locator('[data-part="title"]')).toHaveText(
      "Show every key",
    );
    await expect(unit.locator('[data-part="details"]')).toHaveCount(0);
  });
});
