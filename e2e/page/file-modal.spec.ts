// That you open a file from a thread by its path, read it at the line the path
// names, and that docket logs that you opened it.
// The cases: the Elm and Go tests of page.

import { test, expect, Locator } from "@playwright/test";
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
import { Server, startServer } from "../helpers/docket";
import {
  barBottom, fileLines, filePath, fileText, frames, markedLine, openedFile, syncLine, whileNumbered, whileShown,
} from "../helpers/screen";
import { session, writeSessionFile } from "../helpers/session";
import { fields, fileLink, questionLine, suggestionOf, thread } from "../threads/you";

const git = (cwd: string, ...args: string[]) =>
  execFileSync("git", ["-c", "user.name=t", "-c", "user.email=t@t", ...args], {
    cwd,
    stdio: "ignore",
  });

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
  git(shop, "add", "web/cart.go");
  git(shop, "commit", "-q", "-m", "cart");
  server = await startServer();
});

test.afterEach(() => {
  server?.stop();
  rmSync(tmp, { recursive: true, force: true });
});

// Session s1, running in shop, asks one thing.
async function asks(question: string, why?: string) {
  writeSessionFile(server.sessions, { pid: 4242, sessionId: "s1", name: "", cwd: shop });
  await session(server.url, "s1", shop).asks([{ question, ...(why && { why }) }], { briefing: "the cart story" });
}

// The paths a thread names that are drawn as links.
const linkIn = (within: Locator) => fileLink(within).and(within.page().getByRole("link"));

// Only a browser shows that the modal keeps the file's white space. The same run
// proves the parts together: a path in a thread opens the file's text, and the
// opening is logged under the page's id.
test("you open a file from a thread, at its line", async ({ page }) => {
  const question = "Does web/cart.go keep carts a day? See web/long.go:150";
  await asks(question, "see web/long.go:150");
  const pageIds = new Set<string>();
  page.on("request", (r) => {
    const id = r.headers()["docket-page"];
    if (id) pageIds.add(id);
  });

  await page.goto(`${server.url}/`);
  const first = thread(page, question);
  const link = linkIn(first).filter({ hasText: /^web\/cart\.go$/ });
  const file = openedFile(page);
  await expect(link).toBeVisible();
  await link.click();

  await expect(whileShown(file)).toHaveCount(1);
  await expect(filePath(file)).toHaveText("web/cart.go");
  const text = fileText(file);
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

  // Only a browser shows that the marked line is scrolled into view.
  await test.step("you open a path with a line, and see that line marked and in view", async () => {
    const long = Array.from({ length: 200 }, (_, i) => `line ${i + 1}`).join(
      "\n",
    );
    writeFileSync(join(shop, "web", "long.go"), `${long}\n`);
    git(shop, "add", "web/long.go");
    git(shop, "commit", "-q", "-m", "long");
    await page.keyboard.press("Escape");
    await expect(file).toHaveCount(0);
    const longLink = linkIn(questionLine(first)).filter({ hasText: /^web\/long\.go:150$/ });
    await expect(longLink).toBeVisible();
    await longLink.click();

    await expect(whileShown(file)).toHaveCount(1);
    const marked = markedLine(file);
    await expect(marked).toHaveCount(1);
    await expect(whileNumbered(marked, 150)).toHaveCount(1);
    await expect(marked).toHaveText("line 150\n", { useInnerText: true });
    await expect
      .poll(
        async () => {
          const line = await marked.boundingBox();
          const box = await file.boundingBox();
          if (!line || !box) return "no box";
          if (line.y < box.y + 1)
            return `above the modal: ${line.y} < ${box.y + 1}`;
          if (line.y + line.height > box.y + box.height - 1)
            return `below the modal: ${line.y + line.height} > ${box.y + box.height - 1}`;
          return "inside";
        },
        { message: "the marked line should sit inside what the modal shows" },
      )
      .toBe("inside");
  });

  // This step alone proves that after you type in one thread, another's path
  // with a line is still a link that opens the file with that line marked, and
  // the field you typed in still holds the typing.
  await test.step("you type in another thread, and a path still opens the file at its line", async () => {
    await asks("How big?");
    await page.keyboard.press("Escape");
    await expect(file).toHaveCount(0);
    const field = fields(thread(page, "How big?"));
    await expect(field).toBeVisible();
    await field.click();
    await page.keyboard.type("abc");

    await expect(field, "the second thread's field should hold the typing").toHaveValue("abc");
    const whyLink = linkIn(suggestionOf(first)).filter({ hasText: /^web\/long\.go:150$/ });
    await expect(whyLink, "web/long.go:150 in the first thread's why should still be a file link").toBeVisible();
    await whyLink.click();
    await expect(whileShown(file)).toHaveCount(1);
    await expect(filePath(file)).toHaveText("web/long.go");
    await expect(markedLine(file)).toHaveCount(1);
    await expect(whileNumbered(markedLine(file), 150)).toHaveCount(1);
  });

  // The modal opens below the bar and ends above the line at the window's
  // bottom.
  await test.step("you read to the end of a long file, between the bar and the line at the window's bottom", async () => {
    await page.keyboard.press("Escape");
    await expect(file).toHaveCount(0);
    await page.route(
      (url) => url.pathname === "/api/snapshot" || url.pathname.endsWith("/answer"),
      (route) => route.abort(),
    );
    await thread(page, "How big?").getByRole("button", { name: "Yes (suggested)" }).click();
    const sync = syncLine(page);
    await expect(sync).toContainText("the board may be out of date", { timeout: 10_000 });

    for (const viewport of [
      { width: 390, height: 844 },
      { width: 1280, height: 720 },
    ]) {
      await page.setViewportSize(viewport);
      await linkIn(suggestionOf(first)).click();
      await expect(whileShown(file)).toHaveCount(1);
      // The modal's own scroll to the marked line comes first.
      await frames(page, 10);
      await file.evaluate((el) => (el.scrollTop = el.scrollHeight));

      expect
        .soft((await file.boundingBox())!.y, `the modal should open below the bar, ${viewport.width} px wide`)
        .toBeGreaterThanOrEqual(await barBottom(page));
      const last = (await fileLines(file).last().boundingBox())!;
      const line = (await sync.boundingBox())!;
      expect
        .soft(last.y + last.height, `the file's last line should end above the line at the window's bottom, ${viewport.width} px wide`)
        .toBeLessThanOrEqual(line.y);

      await page.keyboard.press("Escape");
      await expect(file).toHaveCount(0);
    }
  });
});
