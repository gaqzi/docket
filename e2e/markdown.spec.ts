// Browser tests of the markdown in a card's longer texts, through the real
// binary. The happy path is a why with a list and a fenced Go block drawn as
// a list and highlighted code; the unhappy path is markup and a script link
// in a why, shown as text and never as elements. A third checks a line break
// in a briefing and a web link. Every other construct and rule is a Go or Elm
// unit test. Each test has its own server because each checks the card id c1.

import { test, expect } from "@playwright/test";
import { chmodSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "./server";

async function postAsk(
  server: Server,
  request: import("@playwright/test").APIRequestContext,
  briefing: string,
  why: string,
) {
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-1",
      briefing,
      asks: [
        {
          question: "Which port?",
          options: ["8080", "9090"],
          recommendation: "8080",
          why,
        },
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
}

test("a why with a list and a fenced code block is drawn as a list and highlighted code", async ({
  page,
  request,
}) => {
  const server = await startServer();
  try {
    await postAsk(
      server,
      request,
      "the story",
      "Two steps:\n- read `go.mod`\n- run it\n\n```go\nfunc main() {}\n```",
    );

    await page.goto(`${server.url}/`);

    const why = page.locator("#card-c1 .why").last();
    const items = why.locator("li");
    await expect(items).toHaveText(["read go.mod", "run it"]);
    await expect(items.first().locator("code")).toHaveText("go.mod");
    await expect(why.locator("pre code")).toHaveText("func main() {}");
    await expect(why.locator("pre code span.tok-kd")).toHaveText("func");
  } finally {
    server.stop();
  }
});

test("markup and a script link in a why are shown as text, not drawn", async ({
  page,
  request,
}) => {
  const server = await startServer();
  try {
    await postAsk(
      server,
      request,
      "the story",
      "<b>bold</b> <script>x()</script>\n\n[go](javascript:alert(1))",
    );

    await page.goto(`${server.url}/`);

    const why = page.locator("#card-c1 .why").last();
    await expect(why).toContainText("<b>bold</b> <script>x()</script>");
    await expect(why.locator("b")).toHaveCount(0);
    await expect(why.locator("script")).toHaveCount(0);
    await expect(why).toContainText("go");
    await expect(why.locator("[href]")).toHaveCount(0);
  } finally {
    server.stop();
  }
});

test("a line break in a briefing shows two lines and a web link opens in a new tab", async ({
  page,
  request,
}) => {
  const server = await startServer();
  try {
    await postAsk(
      server,
      request,
      "Where it stands.\nWhat waits on it. See [the docs](https://example.com/docs)",
      "It is quick.",
    );

    await page.goto(`${server.url}/`);

    const briefing = page.locator('[data-part="source"] [data-part="briefing"]');
    await expect(briefing).toContainText("Briefing: Where it stands.");
    await expect(briefing.locator("br")).toHaveCount(1);
    await expect(briefing).toContainText("What waits on it.");
    const link = briefing.getByRole("link", { name: "the docs" });
    await expect(link).toHaveAttribute("href", "https://example.com/docs");
    await expect(link).toHaveAttribute("target", "_blank");
  } finally {
    server.stop();
  }
});

for (const scheme of ["light", "dark"] as const) {
  test(`code draws on zenburn's own ground with zenburn's token colours in the ${scheme} scheme`, async ({
    page,
    request,
  }) => {
    const server = await startServer();
    try {
      await postAsk(
        server,
        request,
        "the story",
        '```go\nfunc main() {\n\ts := "hi" // note\n\t_ = 42\n}\n```',
      );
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
    } finally {
      server.stop();
    }
  });
}

const ask = (why: string, details: object[] = []) => ({
  question: "Which port?",
  options: ["8080", "9090"],
  recommendation: "8080",
  why,
  details,
});

test("a why nested 2,000 deep and a detail and briefing nested 5,200 deep leave the page drawn", async ({
  page,
  request,
}) => {
  const server = await startServer();
  try {
    const errors: Error[] = [];
    page.on("pageerror", (error) => errors.push(error));
    const posted = await request.post(`${server.url}/api/asks`, {
      data: {
        session: "s1",
        project: "/work/shop",
        source: "story-1",
        briefing: "the story",
        asks: [ask(">".repeat(2000) + "a"), ask("ordinary")],
      },
    });
    expect(posted.status(), "POST /api/asks should succeed").toBe(200);
    const deepest = ">".repeat(5200) + "a";
    const deepPosted = await request.post(`${server.url}/api/asks`, {
      data: {
        session: "s2",
        project: "/work/cart",
        source: "story-2",
        briefing: deepest,
        asks: [ask("short", [{ title: "Deep", body: deepest }])],
      },
    });
    expect(deepPosted.status(), "POST /api/asks should succeed").toBe(200);

    await page.goto(`${server.url}/`);

    await expect(page.locator("#card-c1 .why").last()).toContainText("a");
    await expect(page.locator("#card-c2 .why").last()).toHaveText("ordinary");
    await expect(page.locator("#card-c3")).toBeVisible();
    await expect(page.locator("#card-c3 details", { hasText: "Deep" })).toContainText("a");
    for (let reload = 0; reload < 2; reload++) {
      const board = await request.get(`${server.url}/api/board`);
      expect(board.status(), "GET /api/board should answer").toBe(200);
      await page.reload();
      await expect(page.locator("#card-c2 .why").last()).toHaveText("ordinary");
      await expect(page.locator("#card-c3")).toBeVisible();
    }
    expect(errors, "the page should raise no error").toEqual([]);
  } finally {
    server.stop();
  }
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

test("two thousand bead ids in a code fence are drawn as links within ten seconds", async ({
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
    const body = "```\n" + "dk-5lb.1 ".repeat(2000) + "\n```";
    const posted = await request.post(`${server.url}/api/asks`, {
      data: {
        session: "s1",
        project: shop,
        source: "story-1",
        briefing: "the story",
        asks: [ask("short", [{ title: "Ids", body }])],
      },
    });
    expect(posted.status(), "POST /api/asks should succeed").toBe(200);

    await page.goto(`${server.url}/`);
    await page.locator("#card-c1 details", { hasText: "Ids" }).locator("summary").click();

    await expect(
      page.locator('#card-c1 details[open] a[data-part="bead-link"]'),
    ).toHaveCount(2000, { timeout: 10_000 });
  } finally {
    server.stop();
    rmSync(tmp, { recursive: true, force: true });
  }
});
