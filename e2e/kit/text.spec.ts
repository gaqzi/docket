// Browser tests of the markdown in a card's longer texts, through the real
// binary. They alone prove that the parsed text reaches the drawn page whole:
// that hostile text and deep nesting leave a real page standing, that two thousand
// bead ids are drawn in time, the computed colours of code, and how a code block
// is laid out: that in a card's text and in a briefing it is set to scroll, not
// auto, and that a wide one scrolls inside its card, not the page, with the next
// paragraph 6 pixels below it. The parsing and its limits are tested in
// internal/richtext/*_test.go, the elements each node is drawn as (links and bead
// ids included) in web/tests/Kit/RichViewTest.elm, the prefix lookup behind
// bead links in internal/server/beads_test.go, and the colour variables in
// internal/server/styleguide_test.go. A source's line is proven here too: that a
// briefing's rest opens on a click, that a link in the line leaves it folded, and
// that a bead source gets its title from the server, also when a later board is
// the first to bring the prefix. Its rules are in
// web/tests/Threads/SourceLineTest.elm and StackSourceTest.elm.

import { test, expect, APIRequestContext } from "@playwright/test";
import { chmodSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";

async function postAsk(
  server: Server,
  request: APIRequestContext,
  data: {
    session: string;
    project?: string;
    source?: string;
    briefing?: string;
    asks: object[];
  },
) {
  const posted = await request.post(`${server.url}/api/asks`, {
    data: { project: "/work/shop", source: "story-1", kind: "story", briefing: "the story", ...data },
  });
  expect(posted.status(), `POST /api/asks for ${data.session} should succeed`).toBe(200);
}

const ask = (why: string, details: object[] = []) => ({
  question: "Which port?",
  options: ["8080", "9090"],
  recommendation: "8080",
  why,
  details,
});

// The stand-in bd names the prefix dk so ids in the text are drawn as links,
// and reads the beads dk-7 and dk-8.
const prefixStandIn = `#!/bin/sh
if [ "$1" = "config" ] && [ "$2" = "get" ] && [ "$3" = "issue_prefix" ]; then
  echo dk
  exit 0
fi
if [ "$1" = "show" ] && [ "$4" = "dk-7" ]; then
  echo '[{"id":"dk-7","title":"Pay by invoice","status":"open"}]'
  exit 0
fi
if [ "$1" = "show" ] && [ "$4" = "dk-8" ]; then
  echo '[{"id":"dk-8","title":"Send the receipt","status":"open"}]'
  exit 0
fi
echo "Error: not found" >&2
exit 1
`;

test("a why with a list and a fenced code block is drawn as a list and highlighted code", async ({
  page,
  request,
}) => {
  const tmp = mkdtempSync(join(tmpdir(), "docket-bd-"));
  const bin = join(tmp, "bin");
  mkdirSync(bin);
  writeFileSync(join(bin, "bd"), prefixStandIn);
  chmodSync(join(bin, "bd"), 0o755);
  const shop = join(tmp, "shop");
  mkdirSync(shop);
  const server = await startServer([], undefined, {
    PATH: `${bin}:${process.env.PATH}`,
  });
  try {
    await postAsk(server, request, {
      session: "s1",
      asks: [ask("Two steps:\n- read `go.mod`\n- run it\n\n```go\nfunc main() {}\n```")],
    }); // c1

    await page.goto(`${server.url}/`);

    const why = page.locator("#card-c1 .why").last();
    const items = why.locator("li");
    await expect(items).toHaveText(["read go.mod", "run it"]);
    await expect(items.first().locator("code")).toHaveText("go.mod");
    await expect(why.locator("pre code")).toHaveText("func main() {}");
    await expect(why.locator("pre code span.tok-kd")).toHaveText("func");

    await test.step("a code block in a card's text is set to scroll sideways", async () => {
      await expect(why.locator("pre"), "the card's code block").toHaveCSS("overflow-x", "scroll");
    });

    await test.step("markup and a script link in a why are shown as text, not drawn", async () => {
      await postAsk(server, request, {
        session: "s2",
        asks: [ask("<b>bold</b> <script>x()</script>\n\n[go](javascript:alert(1))")],
      }); // c2

      await page.goto(`${server.url}/`);

      const why = page.locator("#card-c2 .why");
      await expect(why.first()).toContainText("<b>bold</b> <script>x()</script>");
      await expect(why.locator("b")).toHaveCount(0);
      await expect(why.locator("script")).toHaveCount(0);
      await expect(why.last()).toContainText("go");
      await expect(why.locator("[href]")).toHaveCount(0);
    });

    await test.step("a line break in a briefing shows two lines and a web link opens in a new tab", async () => {
      await postAsk(server, request, {
        session: "s3",
        briefing: "Where it stands.\nWhat waits on it. See [the docs](https://example.com/docs)",
        asks: [ask("It is quick.")],
      }); // c3

      await page.goto(`${server.url}/`);

      const briefing = page
        .locator('[data-part="source"]', { has: page.locator("#card-c3") })
        .locator('[data-part="briefing"]');
      const line = briefing.locator('[data-part="source-line"]');
      await expect(line).toHaveText("story-1 · Where it stands.");
      await expect(briefing.getByText("What waits on it.")).toBeHidden();

      await line.click();

      await expect(briefing.getByText("What waits on it.")).toBeVisible();
      const link = briefing.getByRole("link", { name: "the docs" });
      await expect(link).toHaveAttribute("href", "https://example.com/docs");
      await expect(link).toHaveAttribute("target", "_blank");
    });

    await test.step("a why nested 2,000 deep and a detail and briefing nested 5,200 deep leave the page drawn", async () => {
      const errors: Error[] = [];
      page.on("pageerror", (error) => errors.push(error));
      await postAsk(server, request, {
        session: "s4",
        asks: [ask(">".repeat(2000) + "a"), ask("ordinary")],
      }); // c4, c5
      const deepest = ">".repeat(5200) + "a";
      await postAsk(server, request, {
        session: "s5",
        project: "/work/cart",
        briefing: deepest,
        asks: [ask("short", [{ title: "Deep", body: deepest }])],
      }); // c6

      await page.goto(`${server.url}/`);

      await expect(page.locator("#card-c4 .why").last()).toContainText("a");
      await expect(page.locator("#card-c5 .why").last()).toHaveText("Suggested: 8080 ordinary");
      await expect(page.locator("#card-c6")).toBeVisible();
      await expect(page.locator("#card-c6 details", { hasText: "Deep" })).toContainText("a");
      for (let reload = 0; reload < 2; reload++) {
        const board = await request.get(`${server.url}/api/board`);
        expect(board.status(), "GET /api/board should answer").toBe(200);
        await page.reload();
        await expect(page.locator("#card-c5 .why").last()).toHaveText("Suggested: 8080 ordinary");
        await expect(page.locator("#card-c6")).toBeVisible();
      }
      expect(errors, "the page should raise no error").toEqual([]);
    });

    await test.step("two thousand bead ids in a code fence are drawn as links within ten seconds", async () => {
      const body = "```\n" + "dk-5lb.1 ".repeat(2000) + "\n```";
      await postAsk(server, request, {
        session: "s6",
        project: shop,
        asks: [ask("short", [{ title: "Ids", body }])],
      }); // c7

      await page.goto(`${server.url}/`);
      await page.locator("#card-c7 details", { hasText: "Ids" }).locator("summary").click();

      await expect(
        page.locator('#card-c7 details[open] a[data-part="bead-link"]'),
      ).toHaveCount(2000, { timeout: 10_000 });
    });

    await test.step("a source that is a bead shows its title before the briefing's first line, whose link leaves the rest folded", async () => {
      await postAsk(server, request, {
        session: "s7",
        project: shop,
        source: "dk-7",
        kind: "story",
        briefing: "Blocks dk-7.\nThe mailer is stubbed.",
        asks: [ask("short")],
      }); // c8
      await postAsk(server, request, {
        session: "s8",
        project: shop,
        source: "dk-8",
        kind: "story",
        briefing: "Blocks the mailer.",
        asks: [ask("short")],
      }); // c9

      await page.goto(`${server.url}/`);

      const source = page.locator('[data-part="source"]', { has: page.locator("#card-c8") });
      const line = source.locator('[data-part="source-line"]');
      await expect(line).toHaveText("dk-7: Pay by invoice · Blocks dk-7.");
      await expect(
        page
          .locator('[data-part="source"]', { has: page.locator("#card-c9") })
          .locator('[data-part="source-line"]'),
      ).toHaveText("dk-8: Send the receipt · Blocks the mailer.");

      await line.locator('[data-part="bead-link"]').click();

      await expect(page.locator('[data-piece="bead-panel"] [data-part="title"]')).toHaveText(
        "Pay by invoice",
      );
      await expect(source.getByText("The mailer is stubbed.")).toBeHidden();
    });

    await test.step("a bead source gets its title when a later board brings the prefix", async () => {
      let bringPrefix = () => {};
      const prefixDue = new Promise<void>((resolve) => (bringPrefix = resolve));
      let loads = 0;
      await page.context().route("**/api/board*", async (route) => {
        if (loads++ > 0) {
          await prefixDue;
          return route.continue();
        }
        const response = await route.fetch();
        const headers = response.headers();
        delete headers.etag; // or the next poll is answered 304, with no prefix
        await route.fulfill({
          response,
          headers,
          json: { ...(await response.json()), prefixes: [] },
        });
      });
      await page.mouse.move(0, 0); // a hovered link would ask for the title itself

      await page.goto(`${server.url}/`);

      const line = page
        .locator('[data-part="source"]', { has: page.locator("#card-c8") })
        .locator('[data-part="source-line"]');
      await expect(line).toHaveText("dk-7 · Blocks dk-7.");

      bringPrefix();

      await expect(line).toHaveText("dk-7: Pay by invoice · Blocks dk-7.");
      await page.context().unroute("**/api/board*");
    });

    const wide = "```\n" + "wide ".repeat(200) + "\n```";
    await postAsk(server, request, {
      session: "s9",
      briefing: `Where it stands.\n\n${wide}`,
      asks: [ask(`${wide}\n\nAfter the block.`)],
    }); // c10
    await page.goto(`${server.url}/`);
    const wideCard = page.locator("#card-c10");
    const wideBlock = wideCard.locator(".why pre");

    await test.step("a code block in a briefing is set to scroll sideways", async () => {
      await expect(
        page
          .locator('[data-part="source"]', { has: wideCard })
          .locator('[data-part="briefing"] pre'),
        "the briefing's code block",
      ).toHaveCSS("overflow-x", "scroll");
    });

    await test.step("a code block wider than its card scrolls inside the card, and the page does not", async () => {
      const block = (await wideBlock.boundingBox())!;
      const card = (await wideCard.boundingBox())!;
      expect(block.x + block.width, "the block's right edge is inside the card").toBeLessThanOrEqual(
        card.x + card.width,
      );
      const scrolled = await wideBlock.evaluate((el) => {
        el.scrollLeft = 100;
        return el.scrollLeft;
      });
      expect(scrolled, "the block scrolls sideways").toBe(100);
      const pageOverflows = await page.evaluate(
        () => document.documentElement.scrollWidth > document.documentElement.clientWidth,
      );
      expect(pageOverflows, "the page does not scroll sideways").toBe(false);
    });

    await test.step("the paragraph after a wide code block starts 6 pixels below it", async () => {
      const block = (await wideBlock.boundingBox())!;
      const after = (await wideCard.locator(".why p", { hasText: "After the block." }).boundingBox())!;
      expect(after.y - (block.y + block.height), "the gap below the block").toBeCloseTo(6, 0);
    });
  } finally {
    server.stop();
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("code draws in zenburn's colours", async ({ page, request }) => {
  const server = await startServer();
  try {
    await postAsk(server, request, {
      session: "s1",
      asks: [ask('```go\nfunc main() {\n\ts := "hi" // note\n\t_ = 42\n}\n```')],
    });

    for (const scheme of ["dark", "light"] as const) {
      await test.step(`${scheme} scheme`, async () => {
        await page.emulateMedia({ colorScheme: scheme });

        await page.goto(`${server.url}/`);

        const block = page.locator("#card-c1 .why").last().locator("pre code");
        const token = (text: string) =>
          block.locator("span", { hasText: new RegExp(`^${text}$`) }).first();
        await expect(block, "the code block's ground").toHaveCSS(
          "background-color",
          "rgb(63, 63, 63)",
        );
        await expect(token("func"), "a keyword's colour").toHaveCSS(
          "color",
          "rgb(240, 223, 175)",
        );
        await expect(token('"hi"'), "a string's colour").toHaveCSS(
          "color",
          "rgb(204, 147, 147)",
        );
        await expect(token("// note"), "a comment's colour").toHaveCSS(
          "color",
          "rgb(127, 159, 127)",
        );
        await expect(token("42"), "a number's colour").toHaveCSS(
          "color",
          "rgb(140, 208, 211)",
        );
      });
    }
  } finally {
    server.stop();
  }
});
