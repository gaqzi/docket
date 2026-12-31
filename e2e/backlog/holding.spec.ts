// That you follow what holds the backlog back down to the beads that wait for
// it. The cases: the Elm and Go tests of backlog.

import { test, expect } from "@playwright/test";
import { startWithProject } from "../helpers/project";
import { openBacklog, unfoldButton, unfoldedRows } from "./you";

// An open task that the bead named blocks.
const task = (id: string, blocker?: string) => ({
  id,
  title: `Bead ${id}`,
  status: "open",
  priority: 2,
  issue_type: "task",
  dependencies: blocker ? [{ issue_id: id, depends_on_id: blocker, type: "blocks" }] : [],
});

test.describe("what holds the backlog back", () => {
  let docket: Awaited<ReturnType<typeof startWithProject>>;

  test.beforeAll(async () => {
    docket = await startWithProject([task("al-1"), task("al-2", "al-1"), task("al-3", "al-2")]);
  });

  test.afterAll(() => {
    docket?.stop();
  });

  test("you unfold the chain behind a bead", async ({ page, request }) => {
    await openBacklog(page, request, docket.server.url);

    await unfoldButton(page, "2 behind").click();

    await expect
      .poll(() => unfoldedRows(page))
      .toEqual([
        { id: "al-2", under: "al-1" },
        { id: "al-3", under: "al-2" },
      ]);
  });
});
