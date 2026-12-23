// Browser tests of bead links through a real page, server and a stand-in bd on
// PATH. Only a browser shows that pointing at an id puts its title box below the
// link and moving off takes it away, and that a long error near the window's
// right edge is kept inside it, wrapped and drawn over the text around it. The
// click run also proves the pieces together: a known id opens its bead and one
// bd cannot find says so in the panel.
// Which texts of an ask hold bead links, other projects' and unknown prefixes
// are tested in web/tests/LinkifyTest.elm, web/tests/PieceBeadTest.elm,
// web/tests/PieceRichTextTest.elm and internal/server/beads_test.go. The 404
// and 502 replies are tested in internal/server/beads_test.go and
// web/tests/BeadTest.elm. Escape and the panel's states are tested in
// web/tests/BeadPanelTest.elm, and kept titles, failed lookups asked again and
// a title that arrives after the pointer left in web/tests/BeadHoverTest.elm.
// The first test's last step, "a bead link still opens after typing in another
// card", alone proves that after the owner types in c2, c1's why still shows a
// bead id as a link that opens its bead and c2's field still holds the typing.
// The step on the sync line proves that the panel ends above it.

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
        kind: "story",
        briefing: "the cart story",
        asks: [
          {
            question: "Does sh-12 need the flag?",
            options: ["Yes", "No"],
            recommendation: "Yes",
            why: "see sh-12",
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
        .locator(`#card-${card} [data-part="question"]`)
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

    await test.step("a bead link still opens after typing in another card", async () => {
      await page.keyboard.press("Escape");
      await expect(panel).toHaveCount(0);
      const field = page.locator("#card-c2 textarea");
      await field.click();
      await page.keyboard.type("abc");

      await expect(field, "c2's field should hold the typing").toHaveValue("abc");
      const whyLink = page.locator('#card-c1 [data-part="suggestion"] a[data-part="bead-link"]', { hasText: /^sh-12$/ });
      await expect(whyLink, "sh-12 in c1's why should still be a bead link").toBeVisible();
      await whyLink.click();
      await expect(panel).toHaveAttribute("data-state", "shown");
      await expect(panel.locator('[data-part="id"]')).toHaveText("sh-12");
      await expect(panel.locator('[data-part="title"]')).toHaveText("Ship the cart");
    });

    await test.step("the end of a long bead is clear of the sync line", async () => {
      await page.keyboard.press("Escape");
      await expect(panel).toHaveCount(0);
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
            notes: Array.from({ length: 100 }, (_, i) => `Note ${i + 1}.`).join("\n\n"),
          },
        ]),
      );
      await page.route(
        (url) => url.pathname === "/api/board" || url.pathname.endsWith("/answer"),
        (route) => route.abort(),
      );
      await page.locator("#card-c2").getByRole("button", { name: "Yes (suggested)" }).click();
      const sync = page.locator('[data-piece="sync"]');
      await expect(sync).toContainText("the board may be out of date", { timeout: 10_000 });

      for (const viewport of [
        { width: 390, height: 844 },
        { width: 1280, height: 720 },
      ]) {
        await page.setViewportSize(viewport);
        await link("c1", "sh-12").click();
        await expect(panel).toHaveAttribute("data-state", "shown");
        await expect(panel.locator('[data-part="notes"]')).toContainText("Note 100.");
        await panel.evaluate((el) => (el.scrollTop = el.scrollHeight));

        const last = (await panel.locator('[data-part="notes"]').boundingBox())!;
        const line = (await sync.boundingBox())!;
        expect
          .soft(last.y + last.height, `the bead's last line should end above the sync line, ${viewport.width} px wide`)
          .toBeLessThanOrEqual(line.y);

        await page.keyboard.press("Escape");
        await expect(panel).toHaveCount(0);
      }
    });
  });
});

test.describe("bead titles on hover", () => {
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

    const posted = await fetch(`${base}/api/asks`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        session: "s1",
        project: shop,
        source: "story-1",
        kind: "story",
        briefing: "the cart story",
        asks: [
          {
            question: "Build sh-12 or sh-99 first?",
            options: ["sh-12", "sh-99"],
            recommendation: "sh-12",
            why: "It is quick.",
          },
        ],
      }),
    });
    expect(posted.status, "POST /api/asks should succeed").toBe(200);
  });

  test.afterAll(() => {
    server?.stop();
    rmSync(tmp, { recursive: true, force: true });
  });

  const link = (page: import("@playwright/test").Page, id: string) =>
    page
      .locator('[data-part="question"]')
      .locator('a[data-part="bead-link"]', { hasText: new RegExp(`^${id}$`) });

  test("pointing at a bead link shows its title below the link, and moving off hides it", async ({
    page,
  }) => {
    await page.goto(`${base}/`);
    const sh12 = link(page, "sh-12");
    const box = page.locator('[data-piece="bead-title"]');
    await expect(sh12).toBeVisible();

    await sh12.hover();

    await expect(box).toHaveAttribute("data-state", "title");
    await expect(box).toHaveText("Ship the cart");
    const linkBox = (await sh12.boundingBox())!;
    const boxBox = (await box.boundingBox())!;
    expect(Math.abs(boxBox.y - (linkBox.y + linkBox.height))).toBeLessThanOrEqual(1);
    expect(Math.abs(boxBox.x - linkBox.x)).toBeLessThanOrEqual(1);
    expect(boxBox.width).toBeLessThanOrEqual(320);
    await expect(page.locator('[data-piece="bead-panel"]')).toHaveCount(0);

    await page.mouse.move(0, 0);

    await expect(box).toHaveCount(0);

    await test.step("a bead bd cannot find says why, inside the window's right edge", async () => {
      await page.setViewportSize({ width: 700, height: 600 });
      await page.goto(`${base}/`);
      await page.addStyleTag({
        content: 'a[data-part="bead-link"] { margin-left: calc(100vw - 260px); }',
      });
      const sh99 = link(page, "sh-99");
      await expect(sh99).toBeVisible();
      const linkBox = (await sh99.boundingBox())!;
      expect(
        linkBox.x + 320,
        "the link should be near enough to the right edge that a 320px box would not fit",
      ).toBeGreaterThan(700);

      await sh99.hover();

      await expect(box).toHaveAttribute("data-state", "error");
      await expect(box).toHaveText(`sh-99 was not found in ${shop}`);
      const boxBox = (await box.boundingBox())!;
      const linkNow = (await sh99.boundingBox())!;
      expect(Math.abs(boxBox.y - (linkNow.y + linkNow.height))).toBeLessThanOrEqual(1);
      expect(Math.abs(boxBox.x + boxBox.width - 700)).toBeLessThanOrEqual(1);
      expect(boxBox.x).toBeLessThan(linkNow.x);
      expect(
        Math.abs(boxBox.width - 320),
        "a text longer than a line is as wide as the box may be",
      ).toBeLessThanOrEqual(1);
      const lines = await box.evaluate((el) => {
        const range = document.createRange();
        range.selectNodeContents(el);
        return new Set(
          Array.from(range.getClientRects()).map((r) => Math.round(r.top)),
        ).size;
      });
      expect(lines, "the text wraps onto more than one line").toBeGreaterThan(1);
      const onTop = await box.evaluate((el) => {
        el.style.pointerEvents = "auto"; // elementFromPoint skips pointer-events: none
        const r = el.getBoundingClientRect();
        const hit = document.elementFromPoint(
          r.x + r.width / 2,
          r.y + r.height / 2,
        );
        return hit !== null && el.contains(hit);
      });
      expect(onTop, "the box is drawn over the text around it").toBe(true);
      await expect(page.locator('[data-piece="bead-panel"]')).toHaveCount(0);
    });
  });
});
