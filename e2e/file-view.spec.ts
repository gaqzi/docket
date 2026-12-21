// Browser tests of the file view: a path in a card opens the file's text in a
// panel. Two paths through the real binary with real git on a temporary work
// tree: a relative path opens the file and is logged, and a path that climbs
// out of the project says so. The link rules, every other refusal, the areas
// and the size limits are Go and Elm unit tests. The last step of the line
// test, "a file link still opens at its line after typing in another card",
// alone proves that after the owner types in c2, c1's path with a line is still
// a link that opens the file with that line marked and c2's field holds the
// typing.

import { test, expect } from "@playwright/test";
import { execFileSync } from "node:child_process";
import {
  mkdirSync,
  mkdtempSync,
  readFileSync,
  realpathSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "./server";

const git = (cwd: string, ...args: string[]) =>
  execFileSync("git", ["-c", "user.name=t", "-c", "user.email=t@t", ...args], {
    cwd,
    stdio: "ignore",
  });

async function post(server: Server, project: string, question: string, why = "It is quick.") {
  writeFileSync(
    join(server.sessions, "4242.json"),
    JSON.stringify({ pid: 4242, sessionId: "s1", cwd: project }),
  );
  const posted = await fetch(`${server.url}/api/asks`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      session: "s1",
      project,
      source: "story-1",
      briefing: "the cart story",
      asks: [
        {
          question,
          options: ["Yes", "No"],
          recommendation: "Yes",
          why,
        },
      ],
    }),
  });
  expect(posted.status, "POST /api/asks should succeed").toBe(200);
}

test.describe("file view", () => {
  let server: Server;
  let tmp: string;
  let shop: string;

  test.beforeEach(async () => {
    tmp = realpathSync(mkdtempSync(join(tmpdir(), "docket-file-")));
    shop = join(tmp, "shop");
    mkdirSync(join(shop, "web"), { recursive: true });
    git(shop, "init", "-q");
    writeFileSync(
      join(shop, "web", "cart.go"),
      "package cart\n\n// Carts are kept a day.\n",
    );
    writeFileSync(join(tmp, "secret.txt"), "hidden\n");
    git(shop, "add", "web/cart.go");
    git(shop, "commit", "-q", "-m", "cart");
    server = await startServer();
  });

  test.afterEach(() => {
    server?.stop();
    rmSync(tmp, { recursive: true, force: true });
  });

  test("a relative path in a card opens the file, and is logged", async ({
    page,
  }) => {
    await post(server, shop, "Does web/cart.go keep carts a day?");
    const pageIds = new Set<string>();
    page.on("request", (r) => {
      const id = r.headers()["docket-page"];
      if (id) pageIds.add(id);
    });

    await page.goto(`${server.url}/`);
    const link = page
      .locator("#card-c1")
      .locator('a[data-part="file-link"]', { hasText: /^web\/cart\.go$/ });
    const panel = page.locator('[data-piece="file-panel"]');
    await expect(link).toBeVisible();
    await link.click();

    await expect(panel).toHaveAttribute("data-state", "shown");
    await expect(panel.locator('[data-part="path"]')).toHaveText("web/cart.go");
    const text = panel.locator('[data-part="text"]');
    await expect(text).toHaveText("package cart\n\n// Carts are kept a day.\n", {
      useInnerText: true,
    });
    await expect(text).toHaveCSS("white-space", /pre/);

    expect(pageIds.size, "the page should use one page id").toBe(1);
    const lines = readFileSync(server.log, "utf8")
      .split("\n")
      .filter((l) => l !== "");
    const last = JSON.parse(lines[lines.length - 1]);
    expect(
      { session: last.session, action: last.action, data: last.data },
      "the log's last line should record the file opening",
    ).toEqual({
      session: [...pageIds][0],
      action: "file.opened",
      data: { session: "s1", project: shop, path: "web/cart.go", status: 200 },
    });
  });

  test("a path with a line scrolls the marked line into the panel's view", async ({
    page,
  }) => {
    const long = Array.from({ length: 200 }, (_, i) => `line ${i + 1}`).join(
      "\n",
    );
    writeFileSync(join(shop, "web", "long.go"), `${long}\n`);
    git(shop, "add", "web/long.go");
    git(shop, "commit", "-q", "-m", "long");
    await post(server, shop, "See web/long.go:150", "see web/long.go:150");

    await page.goto(`${server.url}/`);
    const link = page
      .locator('#card-c1 [data-part="question"]')
      .locator('a[data-part="file-link"]', { hasText: /^web\/long\.go:150$/ });
    const panel = page.locator('[data-piece="file-panel"]');
    await expect(link).toBeVisible();
    await link.click();

    await expect(panel).toHaveAttribute("data-state", "shown");
    const marked = panel.locator('[data-part="line"][data-marked="true"]');
    await expect(marked).toHaveCount(1);
    await expect(marked).toHaveAttribute("data-line", "150");
    await expect(marked).toHaveText("line 150\n", { useInnerText: true });
    await expect
      .poll(
        async () => {
          const line = await marked.boundingBox();
          const box = await panel.boundingBox();
          if (!line || !box) return "no box";
          if (line.y < box.y + 1) return `above the panel: ${line.y} < ${box.y + 1}`;
          if (line.y + line.height > box.y + box.height - 1)
            return `below the panel: ${line.y + line.height} > ${box.y + box.height - 1}`;
          return "inside";
        },
        { message: "the marked line should sit inside the panel's viewport" },
      )
      .toBe("inside");

    await test.step("a file link still opens at its line after typing in another card", async () => {
      await post(server, shop, "How big?");
      await page.keyboard.press("Escape");
      await expect(panel).toHaveCount(0);
      const field = page.locator("#card-c2 textarea");
      await expect(field).toBeVisible();
      await field.click();
      await page.keyboard.type("abc");

      await expect(field, "c2's field should hold the typing").toHaveValue("abc");
      const whyLink = page.locator("#card-c1").locator('[data-part="rich-text"] a[data-part="file-link"]', { hasText: /^web\/long\.go:150$/ });
      await expect(whyLink, "web/long.go:150 in c1's why should still be a file link").toBeVisible();
      await whyLink.click();
      await expect(panel).toHaveAttribute("data-state", "shown");
      await expect(panel.locator('[data-part="path"]')).toHaveText("web/long.go");
      await expect(marked).toHaveAttribute("data-line", "150");
    });
  });

  test("a path that climbs out of the project says it is outside", async ({
    page,
  }) => {
    await post(server, shop, "Is ../secret.txt read?");

    await page.goto(`${server.url}/`);
    const link = page
      .locator("#card-c1")
      .locator('a[data-part="file-link"]', { hasText: /^\.\.\/secret\.txt$/ });
    const panel = page.locator('[data-piece="file-panel"]');
    await expect(link).toBeVisible();
    await link.click();

    await expect(panel).toHaveAttribute("data-state", "error");
    await expect(panel.locator('[data-part="error"]')).toHaveText(
      `../secret.txt is outside ${shop}`,
    );
    await expect(panel.locator('[data-part="text"]')).toHaveCount(0);
  });
});
