// That you widen the modal of a file by its corner, and a bead's modal then has
// that width too, after a reload.
// No other test drags the corner: only a browser resizes a modal by its CSS.

import { test, expect, Locator, Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";
import { bdStandIn, writeProject } from "../helpers/project";
import { beadLinkIn, box, frames, openedBead, openedFile, whileShown } from "../helpers/screen";
import { session, writeSessionFile } from "../helpers/session";
import { fileLink, questionLine, thread } from "../threads/you";

const git = (cwd: string, ...args: string[]) =>
  execFileSync("git", ["-c", "user.name=t", "-c", "user.email=t@t", ...args], { cwd, stdio: "ignore" });

let tmp: string;
let server: Server | undefined;

test.beforeEach(() => {
  tmp = realpathSync(mkdtempSync(join(tmpdir(), "docket-widen-")));
});

test.afterEach(() => {
  server?.stop();
  server = undefined;
  rmSync(tmp, { recursive: true, force: true });
});

const widthOf = async (modal: Locator) => {
  const { left, right } = await box(modal);
  return right - left;
};

// Drags the grip at the modal's bottom right corner by that much and lets go.
async function dragCorner(page: Page, modal: Locator, by: { x: number; y: number }) {
  const { right, bottom } = await box(modal);
  const grip = { x: right - 5, y: bottom - 5 };
  await page.mouse.move(grip.x, grip.y);
  await page.mouse.down();
  await page.mouse.move(grip.x + by.x, grip.y + by.y, { steps: 5 });
  await page.mouse.up();
  await frames(page, 2);
}

test("you widen a file by its corner, and beads have that width too", async ({ page }) => {
  const shop = join(tmp, "shop");
  writeProject(shop, "sh", [{ id: "sh-12", title: "Ship the cart", status: "open", description: "Carts are kept a day." }]);
  mkdirSync(join(shop, "docs"));
  writeFileSync(join(shop, "docs/notes.txt"), "Carts are kept a day.\n");
  git(shop, "init", "-q");
  git(shop, "add", "docs/notes.txt");
  git(shop, "commit", "-q", "-m", "notes");
  server = await startServer([], undefined, bdStandIn(tmp));
  writeSessionFile(server.sessions, { pid: 4242, sessionId: "s1", name: "", cwd: shop });
  const question = "Does sh-12 follow docs/notes.txt?";
  await session(server.url, "s1", shop).asks([{ question }], { briefing: "the cart story" });
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(`${server.url}/`);
  const asked = questionLine(thread(page, question));
  const file = openedFile(page);
  const bead = openedBead(page);

  await test.step("you drag the corner to the right, and only the right edge moves", async () => {
    await fileLink(asked).click();
    await expect(whileShown(file)).toHaveCount(1);
    const before = await box(file);
    expect(before.right - before.left, "the width before any drag").toBeCloseTo(480, 0);

    await dragCorner(page, file, { x: 200, y: 0 });

    expect(await widthOf(file)).toBeCloseTo(680, 0);
    expect((await box(file)).left, "the left edge").toBeCloseTo(before.left, 1);
  });

  await test.step("you reload and open a bead, and it is as wide", async () => {
    await page.reload();
    await beadLinkIn(asked, "sh-12").click();
    await expect(whileShown(bead)).toHaveCount(1);

    expect(await widthOf(bead)).toBeCloseTo(680, 0);
  });

  await test.step("you let go outside the bead, and it stays open with no text selected", async () => {
    await dragCorner(page, bead, { x: -100, y: 200 });

    await expect(bead).toBeVisible();
    expect(await widthOf(bead)).toBeCloseTo(580, 0);
    expect(await page.evaluate(() => String(getSelection())), "the selected text").toBe("");
  });
});
