// Browser test of opening the earlier card from a follow-up's quote of it,
// with a closed log file of a restarted docket behind it. It alone proves what
// only a real browser and server show: the whole card read from that file, a
// press on anything but its question line folding nothing, a reload of a page
// with the quote open drawing it short, Enter opening it with the focus kept on
// its button, the keys then acting on the follow-up and not on the quoted card,
// and, with the file deleted, a press saying the card is gone.
//
// The reply of GET /api/cards/{id}, the reading of closed files and the other
// refusals are go tests (internal/server). What the quote shows short, open,
// loading and refused, the marked answer and an unreachable server are
// elm-test (web/tests).

import { test, expect } from "@playwright/test";
import {
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { frames } from "../helpers/screen";
import { restartServer, Server, startServer } from "../helpers/docket";

const refusal = "thread c1 is no longer in docket's log files";

let server: Server | undefined;
let logDir: string;

test.beforeEach(() => {
  logDir = mkdtempSync(join(tmpdir(), "docket-e2e-log-"));
});

test.afterEach(() => {
  server?.stop();
  rmSync(logDir, { recursive: true, force: true });
});

const closedFiles = () =>
  readdirSync(logDir).filter((name) => /^log-.*\.jsonl$/.test(name));

test("a press on the quote opens the earlier card from a closed log file, and says when that file is gone", async ({
  page,
  request,
}) => {
  const log = join(logDir, "log.jsonl");
  server = await startServer([], log);
  const url = server.url;
  const post = async (path: string, data: unknown) => {
    const reply = await request.post(`${url}${path}`, {
      headers: { "Docket-Page": "builder" },
      data,
    });
    expect(reply.status(), `POST ${path} should succeed`).toBe(200);
  };
  const restart = async () => {
    server?.stop();
    server = await restartServer(url, [], log);
  };
  const ask = (question: string, extra: object) => ({
    session: "s1",
    project: "/work/shop",
    source: "story-1",
    kind: "story",
    briefing: "The server needs a port",
    asks: [
      {
        question,
        options: ["8080", "9090"],
        recommendation: "Use 8080",
        why: "It is free on every machine.",
        ...extra,
      },
    ],
  });

  await post(
    "/api/asks",
    ask("Which port?", {
      details: [{ title: "Today", body: "We use **4747**." }],
    }),
  );
  await post("/api/cards/c1/answer", { answer: "9090" });
  await post("/api/sessions/s1/send", {});
  await post("/api/sessions/s1/claim", {});

  // A log whose first line is of a day long over, so that docket, with no card
  // open, answered or parked, goes on in a new file at its next line. That line
  // is s1's own, as a session with nothing open that no running process holds
  // leaves as a new file starts, unless its line is the one that starts it.
  server.stop();
  writeFileSync(
    log,
    readFileSync(log, "utf8").replace(/"at":"\d{4}-\d{2}-\d{2}/, '"at":"2026-03-10'),
  );
  server = await restartServer(url, [], log);
  await post("/api/sessions/s1/off", {});
  expect(closedFiles(), "c1 should be in a closed file").toHaveLength(1);
  expect(
    readFileSync(join(logDir, closedFiles()[0]), "utf8"),
    "the closed file should hold c1's ask",
  ).toMatch(/"asks\.posted".*"Which port\?"/);
  await post("/api/asks", ask("Which host?", { follows: "c1" }));
  await restart();

  await page.goto(`${url}/`);
  const card = page.locator("#card-c2");
  const quote = card.locator('[data-part="follows"]');
  const press = card.getByRole("button", { name: /Which port\?/ });
  const detail = quote.locator("strong", { hasText: "4747" });
  const expectShort = async () => {
    await expect(press).toHaveAttribute("aria-expanded", "false");
    await expect(detail).toHaveCount(0);
  };
  const expectOpen = async () => {
    await expect(press).toHaveAttribute("aria-expanded", "true");
    await expect(detail).toBeVisible();
  };

  await test.step("a press on the quote opens the whole earlier card from the closed file", async () => {
    await expectShort();

    await press.click();

    await expectOpen();
    await expect(quote).toContainText("The server needs a port");
    await expect(quote).toContainText("It is free on every machine.");
  });

  await test.step("a press on the open quote's briefing folds nothing", async () => {
    await quote.locator('[data-part="follows-briefing"]').click();
    // The page redraws on a later frame, so a fold would not show at once.
    await frames(page, 2);

    await expectOpen();
  });

  await test.step("after a reload with the quote open it is short again", async () => {
    await page.reload();

    await expectShort();
  });

  await test.step("a press on the open quote's question line folds it", async () => {
    await press.click();
    await expectOpen();

    await press.click();

    await expectShort();
    await expect(quote.locator('[data-part="follows-answer"]')).toHaveText("9090");
  });

  await test.step("Enter on the focused quote opens it and keeps the focus on its button", async () => {
    await press.focus();

    await page.keyboard.press("Enter");

    await expectOpen();
    await expect(press).toBeFocused();
  });

  await test.step("b beside the open quote picks on the follow-up", async () => {
    const picked = card.getByRole("button", { name: "9090 ✓", exact: true });
    await expect(card).toHaveAttribute("data-state", "open");
    await expect(picked).toHaveCount(0);

    await page.keyboard.press("b");

    await expect(card).toHaveAttribute("data-state", "answered, picked");
    await expect(picked).toBeVisible();
  });

  await test.step("with the closed file deleted a press says the card is gone", async () => {
    for (const name of closedFiles()) rmSync(join(logDir, name));
    await page.reload();

    await press.click();

    await expect(quote).toContainText(refusal);
    await expect(quote.locator('[data-part="follows-question"]')).toHaveText("Which port?");
    await expect(quote.locator('[data-part="follows-answer"]')).toHaveText("9090");
  });
});
