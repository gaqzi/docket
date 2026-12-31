// That you open a story's bead from its dot on Trends, which you reach from the
// bar. The cases: the Elm tests of trends, and the Go tests of trend.

import { test, expect } from "@playwright/test";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Server, startServer } from "../helpers/docket";
import { bdStandIn, projectKnown, writeProject } from "../helpers/project";
import { session } from "../helpers/session";
import { openedBead, pressSection } from "../helpers/screen";

let server: Server;
let tmp: string;

test.afterEach(() => {
  server?.stop();
  rmSync(tmp, { recursive: true, force: true });
});

test("you open a story's bead from its dot on Trends", async ({ page }) => {
  tmp = mkdtempSync(join(tmpdir(), "docket-trends-"));
  const env = bdStandIn(tmp);
  const shop = join(tmp, "shop");
  writeProject(shop, "sh", [{ id: "sh-1", title: "Count the carts", status: "closed", priority: 1, issue_type: "task" }]);
  // A log as a cost look leaves it, of a story closed two days ago, which is on
  // a day before today wherever the test runs.
  const closedAt = new Date(Date.now() - 48 * 60 * 60 * 1000).toISOString().replace(/\.\d+Z$/, "Z");
  const cost = {
    project: shop, bead: "sh-1", title: "Count the carts", type: "task", closedAt, rule: 2,
    deliveryMinutes: 60, workingMinutes: 43, models: {}, roles: [],
  };
  const log = join(tmp, "log.jsonl");
  writeFileSync(log, `${JSON.stringify({ seq: 1, at: closedAt, session: "", action: "bead.cost", data: cost })}\n`);
  server = await startServer([], log, env);
  // docket reads a bead only of a project it knows, here by a session in it.
  await session(server.url, "s1", shop).asks([{ question: "Which first?", options: ["Carts", "Fonts"] }], { briefing: "the carts" });
  await projectKnown(page.request, server.url, "shop");

  await page.goto(server.url);
  await pressSection(page, "/trends");
  await page.getByRole("button", { name: /^sh-1, Count the carts/ }).first().click();

  await expect(openedBead(page)).toContainText("Count the carts");
});
