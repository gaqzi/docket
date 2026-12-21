// Browser test of startServer itself: two servers started at once. The
// failure paths (a docket that cannot start, one that never prints its
// address) are node tests in server.test.ts. What the address line looks
// like is a Go unit test.

import { test, expect } from "@playwright/test";
import { startServer } from "./server";

test("two servers started at once get different addresses and both answer", async () => {
  const [one, two] = await Promise.all([startServer(), startServer()]);
  try {
    const answers = await Promise.all([
      fetch(`${one.url}/api/board`),
      fetch(`${two.url}/api/board`),
    ]);

    expect(one.url).not.toBe(two.url);
    expect(answers.map((a) => a.status)).toEqual([200, 200]);
  } finally {
    one.stop();
    two.stop();
  }
});
