// Browser tests of the markdown in a card's longer texts, through the real
// binary. They alone prove that the parsed text reaches the drawn page whole:
// that hostile text and deep nesting leave a real page standing, that two
// thousand bead ids are drawn in time, and the computed colours of code. The
// parsing and its limits are tested in internal/richtext/*_test.go, the
// elements each node is drawn as (links and bead ids included) in
// web/tests/PieceRichTextTest.elm, the prefix lookup behind bead links in
// internal/server/beads_test.go, and the colour variables in
// internal/server/styleguide_test.go.

import { test, expect, APIRequestContext } from "@playwright/test";
import { chmodSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "./server";

async function postAsk(
  server: Server,
  request: APIRequestContext,
  data: { session: string; project?: string; briefing?: string; asks: object[] },
) {
  const posted = await request.post(`${server.url}/api/asks`, {
    data: { project: "/work/shop", source: "story-1", briefing: "the story", ...data },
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

// The stand-in bd names the prefix dk so ids in the text are drawn as links.
const prefixStandIn = `#!/bin/sh
if [ "$1" = "config" ] && [ "$2" = "get" ] && [ "$3" = "issue_prefix" ]; then
  echo dk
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

    await test.step("markup and a script link in a why are shown as text, not drawn", async () => {
      await postAsk(server, request, {
        session: "s2",
        asks: [ask("<b>bold</b> <script>x()</script>\n\n[go](javascript:alert(1))")],
      }); // c2

      await page.goto(`${server.url}/`);

      const why = page.locator("#card-c2 .why").last();
      await expect(why).toContainText("<b>bold</b> <script>x()</script>");
      await expect(why.locator("b")).toHaveCount(0);
      await expect(why.locator("script")).toHaveCount(0);
      await expect(why).toContainText("go");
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
      await expect(briefing).toContainText("Briefing: Where it stands.");
      await expect(briefing.locator("br")).toHaveCount(1);
      await expect(briefing).toContainText("What waits on it.");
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
      await expect(page.locator("#card-c5 .why").last()).toHaveText("ordinary");
      await expect(page.locator("#card-c6")).toBeVisible();
      await expect(page.locator("#card-c6 details", { hasText: "Deep" })).toContainText("a");
      for (let reload = 0; reload < 2; reload++) {
        const board = await request.get(`${server.url}/api/board`);
        expect(board.status(), "GET /api/board should answer").toBe(200);
        await page.reload();
        await expect(page.locator("#card-c5 .why").last()).toHaveText("ordinary");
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
