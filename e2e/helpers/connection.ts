// The way between the page and docket, gone wrong: a reply lost, a request
// held, docket out of reach and back again. path is the address the act takes,
// as Playwright's route reads it. Also a proxy in front of docket whose replies
// a test sets, and a device with a docket of its own behind one.

import { test, type Browser, type BrowserContext, type Page, type Route } from "@playwright/test";
import { createServer, request as send, type IncomingMessage, type ServerResponse } from "node:http";
import type { AddressInfo } from "node:net";
import { listenRetried, Server, startServer } from "./docket";

type Path = string | RegExp;

// Docket takes the next request to path, and the page never hears its reply.
// Later requests pass. Returns a wait until that reply is lost.
export async function loseReply(page: Page, path: Path): Promise<() => Promise<void>> {
  let done = () => {};
  const lost = new Promise<void>((resolve) => (done = resolve));
  await page.context().route(
    path,
    async (route) => {
      await route.fetch();
      await route.abort();
      done();
    },
    { times: 1 },
  );
  return () => lost;
}

// Holds the next request to path before docket has it. Later requests pass.
// Returns what waits for the held request and lets it through.
export async function holdRequest(page: Page, path: Path): Promise<() => Promise<void>> {
  let arrived: (route: Route) => void = () => {};
  const held = new Promise<Route>((resolve) => (arrived = resolve));
  await page.context().route(path, (route) => arrived(route), { times: 1 });
  return async () => (await held).continue();
}

// Fails every request to path, by default all of docket's API, before docket
// has it. Returns what brings docket back.
export async function outOfReach(page: Page, path: Path = "**/api/**"): Promise<() => Promise<void>> {
  const fail = (route: Route) => route.abort();
  await page.context().route(path, fail);
  return () => page.context().unroute(path, fail);
}

// What the proxy does with a request: passes it on, at once or after a wait;
// drops its connection, before docket has the request or, "lost", once docket
// has answered it; answers 502; never says anything; sends the start of a
// reply and never ends it; passes the reply on in pieces over 13 s, the longest
// gap 8 s; passes a page on with its flags respelled, or without the text saying
// how it was served; answers
// as a network's sign-in page does, naming no build; answers 404; answers with a script of its
// own, or with a reply taken earlier; passes the reply on naming another build;
// passes it still naming the proxy, which docket refuses; or takes docket's
// reply at once and sends it on only when told to.
type Held = { headers: Record<string, string>; body: Buffer };
export type Reply =
  | "pass"
  | { after: number }
  | "drop"
  | "bad gateway"
  | "silence"
  | "unfinished"
  | "unrewritten"
  | "in pieces"
  | "respelled"
  | "unserved"
  | "sign in"
  | "not found"
  | "lost"
  | { script: string }
  | { held: Held }
  | { build: string }
  | { until: Promise<void> };
export type Replies = (path: string) => Reply;

export const addresses = ["/", "/work", "/backlog", "/feed", "/trends"];
export const isPageFile = (path: string) => [...addresses, "/app.js", "/style.css"].includes(path);

export const passAll: Replies = () => "pass";
export const everything = (reply: Reply): Replies => () => reply;
export const pageFiles = (reply: Reply): Replies => (path) => (isPageFile(path) ? reply : "pass");

// A reply the proxy holds until the step lets it go, for a file that must not
// arrive before something else has happened, however slow the machine.
export function holdBack() {
  let letGo = () => {};
  const until = new Promise<void>((done) => (letGo = done));
  return { reply: { until }, letGo };
}

const contentType = (path: string) =>
  path === "/app.js" ? "text/javascript" : path === "/style.css" ? "text/css" : "text/html; charset=utf-8";

// Stands in front of docket, as the HTTPS address does.
async function startProxy(target: string) {
  const proxy = {
    url: "",
    target,
    replies: passAll,
    // Closes the listener and every connection, so that new ones are refused.
    refuse: () =>
      new Promise<void>((done) => {
        if (!listener.listening) return done();
        listener.close(() => done());
        listener.closeAllConnections();
      }),
    accept: () => listenRetried(listener, port),
    close: async () => {
      timers.forEach(clearTimeout);
      await proxy.refuse();
    },
  };
  const timers = new Set<NodeJS.Timeout>();

  // Sends the reply's headers at once and its body in 4 pieces. The 8 s between
  // the first two is under the worker's 10 s limit on silence.
  const sendInPieces = async (reply: IncomingMessage, res: ServerResponse) => {
    res.flushHeaders();
    const body = Buffer.concat(await reply.toArray());
    const times = [1000, 9000, 11_000, 13_000];
    const size = Math.ceil(body.length / times.length);
    times.forEach((after, i) => {
      const timer = setTimeout(() => {
        timers.delete(timer);
        res.write(body.subarray(i * size, (i + 1) * size));
        if (i === times.length - 1) res.end();
      }, after);
      timers.add(timer);
    });
  };

  // Sends a page with a text spelled another way, so that the worker's rewrite
  // does not find it.
  const sendRespelled = async (reply: IncomingMessage, res: ServerResponse, [from, to]: [string, string]) => {
    const body = Buffer.concat(await reply.toArray())
      .toString()
      .replace(from, to);
    const { "content-length": _, "transfer-encoding": __, ...headers } = reply.headers;
    res.writeHead(reply.statusCode!, { ...headers, "content-length": Buffer.byteLength(body) }).end(body);
  };

  const sendWhenLetGo = async (reply: IncomingMessage, res: ServerResponse, until: Promise<void>) => {
    // Read now: docket may be restarted before the reply is let go.
    const body = Buffer.concat(await reply.toArray());
    await until;
    // The worker may have given the request up.
    if (!res.destroyed) res.writeHead(reply.statusCode!, reply.headers).end(body);
  };

  const passOn = (
    req: IncomingMessage,
    res: ServerResponse,
    {
      rewrite = true,
      inPieces = false,
      lost = false,
      respelled = undefined as [string, string] | undefined,
      build = "",
      until = undefined as Promise<void> | undefined,
    } = {},
  ) => {
    const headers = { ...req.headers };
    // Docket serves only requests that name its own address.
    if (rewrite) {
      headers.host = new URL(proxy.target).host;
      if (headers.origin) headers.origin = proxy.target;
    }
    const upstream = send(`${proxy.target}${req.url}`, { method: req.method, headers, agent: false }, (reply) => {
      if (lost) return void reply.resume().on("end", () => res.destroy());
      if (respelled) return void sendRespelled(reply, res, respelled);
      if (until) return void sendWhenLetGo(reply, res, until);
      res.writeHead(reply.statusCode!, build ? { ...reply.headers, "docket-page-build": build } : reply.headers);
      if (inPieces) void sendInPieces(reply, res);
      else reply.pipe(res);
    });
    upstream.on("error", () => (res.headersSent ? res.destroy() : res.writeHead(502).end()));
    res.on("close", () => upstream.destroy());
    req.pipe(upstream);
  };

  const listener = createServer((req, res) => {
    const path = new URL(req.url!, "http://proxy").pathname;
    const reply = proxy.replies(path);
    if (reply === "pass") return passOn(req, res);
    if (reply === "unrewritten") return passOn(req, res, { rewrite: false });
    if (reply === "in pieces") return passOn(req, res, { inPieces: true });
    if (reply === "lost") return passOn(req, res, { lost: true });
    if (reply === "respelled") return passOn(req, res, { respelled: ["flags: {page:", "flags: { page:"] });
    if (reply === "unserved") return passOn(req, res, { respelled: ['served: "docket"', 'served:"docket"'] });
    if (reply === "sign in") return void res.writeHead(200, { "content-type": contentType("/") }).end("<p>sign in</p>");
    if (reply === "drop") return void req.socket.destroy();
    if (reply === "bad gateway") return void res.writeHead(502).end("Bad Gateway");
    if (reply === "silence") return;
    if (reply === "not found") return void res.writeHead(404).end("404 page not found");
    if (reply === "unfinished") {
      res.writeHead(200, { "content-type": contentType(path), "content-length": "1000000" });
      return void res.write(" ");
    }
    if ("held" in reply) return void res.writeHead(200, reply.held.headers).end(reply.held.body);
    if ("script" in reply) return void res.writeHead(200, { "content-type": "text/javascript" }).end(reply.script);
    if ("build" in reply) return passOn(req, res, { build: reply.build });
    if ("until" in reply) return passOn(req, res, { until: reply.until });
    const timer = setTimeout(() => {
      timers.delete(timer);
      if (!req.socket.destroyed) passOn(req, res);
    }, reply.after);
    timers.add(timer);
  });

  let port = 0;
  await proxy.accept();
  port = (listener.address() as AddressInfo).port;
  proxy.url = `http://127.0.0.1:${port}`;
  return proxy;
}

export type Proxy = Awaited<ReturnType<typeof startProxy>>;

// One owner's device and the docket it reaches through the proxy.
export type Device = {
  context: BrowserContext;
  page: Page;
  proxy: Proxy;
  server: Server;
  // Restarts docket from another binary, behind the same address.
  restart: (binary: string) => Promise<void>;
};

async function onDevice(browser: Browser, run: (device: Device) => Promise<void>) {
  let server: Server | undefined;
  let proxy: Proxy | undefined;
  let context: BrowserContext | undefined;
  try {
    server = await startServer();
    proxy = await startProxy(server.url);
    context = await browser.newContext();
    // So that a step fails by itself, well before the test's time is up.
    context.setDefaultTimeout(10_000);
    const device: Device = {
      context,
      page: await context.newPage(),
      proxy,
      server,
      restart: async (binary) => {
        server!.stop();
        server = await startServer([], undefined, {}, undefined, binary);
        device.server = server;
        device.proxy.target = server.url;
      },
    };
    await run(device);
  } finally {
    await context?.close();
    await proxy?.close();
    server?.stop();
  }
}

// Runs named steps side by side, each on a device of its own. Every step runs
// to its end, so that one failure hides no other.
export async function runSideBySide(browser: Browser, steps: Record<string, (device: Device) => Promise<void>>) {
  const names = Object.keys(steps);
  const results = await Promise.allSettled(
    names.map((name) => test.step(name, () => onDevice(browser, steps[name]))),
  );
  const failed = results.flatMap((result, i) =>
    result.status === "rejected" ? [`${names[i]}\n${result.reason?.message ?? result.reason}`] : [],
  );
  if (failed.length) throw new Error(`${failed.length} of ${names.length} steps failed\n\n${failed.join("\n\n")}`);
}
