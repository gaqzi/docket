// Which loads the service worker takes for loads of the page, so that they come
// up from the kept one when docket cannot be reached. One address with a query
// is driven in a browser, by e2e/connection/no-docket.spec.ts.

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { runInNewContext } from "node:vm";

const source = readFileSync(join(import.meta.dirname, "../../web/sw.js"), "utf8");

// Whether the worker answers a load of the address itself.
function loadsThePage(address: string): boolean {
  const listeners: Record<string, (event: unknown) => void> = {};
  const origin = "http://docket";
  const self = {
    location: { origin },
    addEventListener: (type: string, listener: (event: unknown) => void) => {
      listeners[type] = listener;
    },
  };
  runInNewContext(source, { self, URL });
  let answered = false;
  listeners.fetch({
    request: { method: "GET", mode: "navigate", url: origin + address },
    // What it answers with needs a docket and a cache, of which there are none.
    respondWith: (reply: Promise<unknown>) => {
      answered = true;
      reply.catch(() => {});
    },
  });
  return answered;
}

test("a load of an address is a load of the page or not", async (t) => {
  const addresses: [string, boolean][] = [
    ["/trends?day=now", true],
    ["/trends?project=alpha", true],
    ["/trends?other=1", false],
    ["/work?day=now", false],
  ];
  for (const [address, want] of addresses) {
    await t.test(address, () => {
      assert.equal(loadsThePage(address), want);
    });
  }
});
