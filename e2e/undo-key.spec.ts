// Browser tests of undoing the last change with u: the card changed last
// goes back as it was and takes focus, whichever card was focused, and u
// with nothing to undo, in a field, or with a modifier does nothing. Which
// message u gives for a model, and its being ignored in fields or with a
// modifier, are Elm unit tests of cardKeyDecoder; these are the paths
// through a real page.

import { test, expect, Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { Server, startServer } from "./server";

let server: Server;
const servers: Server[] = [];

test.beforeEach(async ({ request }) => {
  server = await startServer();
  servers.push(server);
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-1",
      briefing: "the next step",
      asks: [
        {
          question: "Which port?",
          options: ["8080", "9090"],
          recommendation: "8080",
          why: "It is the simplest.",
        },
        {
          question: "Which title?",
          options: ["yes", "no"],
          recommendation: "yes",
          why: "It is the simplest.",
        },
      ],
    },
  });
  expect(posted.status(), "POST /api/asks should succeed").toBe(200);
});

test.afterEach(() => {
  for (const s of servers.splice(0)) s.stop();
});

const place = (page: Page, card: string) => page.locator(`#card-${card}`);

const option = (page: Page, card: string, name: string) =>
  page.locator(`#card-${card}`).getByRole("button", { name, exact: true });

const field = (page: Page, card: string) => place(page, card).getByRole("textbox");

type Undo = { status: number };

// Records the answer of every POST /api/undo the page makes.
function recordUndos(page: Page): Undo[] {
  const undos: Undo[] = [];
  page.on("response", (r) => {
    if (r.request().method() === "POST" && r.url().includes("/api/undo")) {
      undos.push({ status: r.status() });
    }
  });
  return undos;
}

async function openOnFirstCard(page: Page) {
  await page.goto(`${server.url}/`);
  await expect(place(page, "c2")).toContainText("Which title?");
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
}

test("u puts an answered card back and focuses it", async ({ page }) => {
  await openOnFirstCard(page);
  await page.keyboard.press("b");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("u");

  await expect(place(page, "c1")).toHaveAttribute("data-state", "open");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
});

test("u puts back the earlier pick of a re-picked card", async ({ page }) => {
  await openOnFirstCard(page);
  await page.keyboard.press("a");
  await expect(option(page, "c1", "8080 (suggested) ✓")).toBeVisible();
  await page.keyboard.press("k");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("b");
  await expect(option(page, "c1", "9090 ✓")).toBeVisible();

  await page.keyboard.press("u");

  await expect(option(page, "c1", "8080 (suggested) ✓")).toBeVisible();
});

test("u puts a parked card back", async ({ page }) => {
  await openOnFirstCard(page);
  await page.keyboard.press("p");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "parked");

  await page.keyboard.press("u");

  await expect(place(page, "c1")).toHaveAttribute("data-state", "open");
});

test("u puts back a typed answer", async ({ page }) => {
  await openOnFirstCard(page);
  await page.keyboard.press("t");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "typing");
  await page.keyboard.type("Ledger");
  await page.keyboard.press("Enter");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, typed");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");

  await page.keyboard.press("u");

  await expect(place(page, "c1")).toHaveAttribute("data-state", "open");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
});

test("u with nothing to undo does nothing", async ({ page }) => {
  const undos = recordUndos(page);
  await openOnFirstCard(page);

  await page.keyboard.press("u");

  // A pick on c2 comes after the request u sent, so once it has landed, a
  // change by u would show on the board.
  await page.keyboard.press("j");
  await page.keyboard.press("a");
  await expect(place(page, "c2")).toHaveAttribute("data-state", "answered, picked");
  expect(undos, "u should ask the server once and be refused").toEqual([{ status: 409 }]);
  await expect(place(page, "c1")).toHaveAttribute("data-state", "open");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
});

test("u still undoes the last change after the page is reloaded", async ({ page }) => {
  await openOnFirstCard(page);
  await page.keyboard.press("b");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");
  await page.reload();
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");

  await page.keyboard.press("u");

  await expect(place(page, "c1")).toHaveAttribute("data-state", "open");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
});

test("u does not undo a card that was sent", async ({ page }) => {
  const undos = recordUndos(page);
  await openOnFirstCard(page);
  await page.keyboard.press("a");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");
  await page.getByRole("button", { name: "Send 1 answer" }).click();
  await expect(place(page, "c1")).toHaveCount(0);

  await page.keyboard.press("u");

  // A pick on c2 comes after the request u sent, so once it has landed, an
  // undo of c1 would show in the log or on the board.
  await page.keyboard.press("j");
  await page.keyboard.press("a");
  await expect(place(page, "c2")).toHaveAttribute("data-state", "answered, picked");
  expect(undos, "u should ask the server once and be refused").toEqual([{ status: 409 }]);
  await expect(place(page, "c1")).toHaveCount(0);
  expect(readFileSync(join(server.dir, "log.jsonl"), "utf8")).not.toContain("card.undone");
});

test("u typed in a field is not an undo", async ({ page }) => {
  const undos = recordUndos(page);
  await openOnFirstCard(page);
  await page.keyboard.press("a");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("t");
  await expect(place(page, "c2")).toHaveAttribute("data-place", "typing");

  await page.keyboard.type("u");

  await expect(field(page, "c2")).toHaveValue("u");
  // Enter answers c2, which comes after any request the u would have sent.
  await page.keyboard.press("Enter");
  await expect(place(page, "c2")).toHaveAttribute("data-state", "answered, typed");
  expect(undos, "no undo should reach the server").toEqual([]);
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");
});

test("u with Ctrl held is not an undo", async ({ page }) => {
  const undos = recordUndos(page);
  await openOnFirstCard(page);
  await page.keyboard.press("a");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");

  await page.keyboard.press("Control+u");

  // A pick on c2 comes after any request Ctrl+u would have sent.
  await page.keyboard.press("b");
  await expect(place(page, "c2")).toHaveAttribute("data-state", "answered, picked");
  expect(undos, "no undo should reach the server").toEqual([]);
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");
});

test("u undoes the last change across two sources of one session", async ({ page, request }) => {
  const posted = await request.post(`${server.url}/api/asks`, {
    data: {
      session: "s1",
      project: "/work/shop",
      source: "story-2",
      briefing: "the step after",
      asks: [
        {
          question: "Which size?",
          options: ["small", "large"],
          recommendation: "small",
          why: "It is the simplest.",
        },
      ],
    },
  });
  expect(posted.status(), "POST /api/asks for story-2 should succeed").toBe(200);
  await page.goto(`${server.url}/`);
  const size = page.locator("[id^=card-]", { hasText: "Which size?" });
  await expect(size).toBeVisible();
  await page.keyboard.press("j");
  await expect(place(page, "c1")).toHaveAttribute("data-place", "focused");
  await page.keyboard.press("a");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");
  await size.getByRole("button", { name: "small (suggested)", exact: true }).click();
  await expect(size).toHaveAttribute("data-state", "answered, picked");

  await page.keyboard.press("u");

  await expect(size).toHaveAttribute("data-state", "open");
  await expect(size).toHaveAttribute("data-place", "focused");
  await expect(place(page, "c1")).toHaveAttribute("data-state", "answered, picked");
});
