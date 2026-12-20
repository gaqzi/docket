// Browser tests of bead links: an id in an ask opens its bead in a panel.
// Two paths through the real binary with a stand-in bd on PATH: a known id
// opens its bead, and an id bd cannot find says so. Other projects, unknown
// prefixes, ids in every text of an ask, the 404 and 502 replies and Escape
// are Go and Elm unit tests.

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
import { Server, startServer } from "./server";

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

test.describe("bead links", () => {
  let server: Server;
  let tmp: string;
  let shop: string;
  let base: string;

  test.beforeAll(async () => {
    tmp = mkdtempSync(join(tmpdir(), "docket-bd-"));
    const bin = join(tmp, "bin");
    mkdirSync(bin);
    writeFileSync(join(bin, "bd"), standIn);
    chmodSync(join(bin, "bd"), 0o755);

    shop = join(tmp, "shop");
    mkdirSync(join(shop, ".fixture"), { recursive: true });
    writeFileSync(join(shop, ".fixture", "prefix"), "sh\n");
    writeFileSync(
      join(shop, ".fixture", "sh-12.json"),
      JSON.stringify([
        {
          id: "sh-12",
          title: "Ship the cart",
          status: "open",
          description: "Carts are kept a day.",
          design: "",
          acceptance_criteria: "",
          notes: "",
        },
      ]),
    );

    server = await startServer([], undefined, {
      PATH: `${bin}:${process.env.PATH}`,
    });
    base = server.url;
  });

  test.afterAll(() => {
    server?.stop();
    rmSync(tmp, { recursive: true, force: true });
  });

  test("a bead id in an ask opens the bead, and a missing one says so", async ({
    page,
    request,
  }) => {
    const posted = await request.post(`${base}/api/asks`, {
      data: {
        session: "s1",
        project: shop,
        source: "story-1",
        briefing: "the cart story",
        asks: [
          {
            question: "Does sh-12 need the flag?",
            options: ["Yes", "No"],
            recommendation: "Yes",
            why: "It is quick.",
          },
          {
            question: "Is sh-99 still open?",
            options: ["Yes", "No"],
            recommendation: "Yes",
            why: "It is quick.",
          },
        ],
      },
    });
    expect(posted.status(), "POST /api/asks should succeed").toBe(200);

    await page.goto(`${base}/`);
    const link = (card: string, id: string) =>
      page
        .locator(`#card-${card}`)
        .locator('a[data-part="bead-link"]', {
          hasText: new RegExp(`^${id}$`),
        });
    const panel = page.locator('[data-piece="bead-panel"]');

    await expect(link("c1", "sh-12")).toBeVisible();
    await link("c1", "sh-12").click();
    await expect(panel).toHaveAttribute("data-state", "shown");
    await expect(panel.locator('[data-part="id"]')).toHaveText("sh-12");
    await expect(panel.locator('[data-part="title"]')).toHaveText(
      "Ship the cart",
    );
    await expect(panel.locator('[data-part="status"]')).toHaveText("open");
    await expect(panel.locator('[data-part="description"]')).toHaveText(
      "Carts are kept a day.",
    );
    for (const part of ["design", "acceptance-criteria", "notes"]) {
      await expect(panel.locator(`[data-part="${part}"]`)).toHaveCount(0);
    }

    await page.keyboard.press("Escape");
    await expect(panel).toHaveCount(0);

    await expect(link("c2", "sh-99")).toBeVisible();
    await link("c2", "sh-99").click();
    await expect(panel).toHaveAttribute("data-state", "error");
    await expect(panel).toContainText(`sh-99 was not found in ${shop}`);
  });
});
