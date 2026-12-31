// The service worker: it shows a pushed message and handles a press on it, sends
// the page's requests to docket, and brings the page up when docket cannot be
// reached. It keeps the last page files
// that reached the device, never the board's data.
const cacheName = "docket-page";
// The addresses the page is loaded from, each with the view it starts at.
const views = {"/": "board", "/work": "work", "/backlog": "backlog", "/feed": "feed", "/trends": "trends"};
// How long a load waits for docket before it shows the kept page.
const patience = 3000;
// A download from which nothing has arrived for this long has stopped. It is as
// long as the page's own check for the board waits.
const silence = 10000;
// How long one set is given to be written to the cache.
const writeLimit = 10000;
// Whether a load of the address is a load of the page. The project and the day
// Trends shows stand in its address, and the page reads them there itself.
const isPage = (url) => Object.hasOwn(views, url.pathname) &&
  (!url.search || (url.pathname === "/trends" && ["project", "day"].some((name) => url.searchParams.has(name))));
// The page as loaded from the address given, and its files.
const pathsAt = (address) => [address, "/app.js", "/style.css"];

const buildOf = (reply) => reply.headers.get("Docket-Page-Build");

// The reply with its body read to its end, so that nothing is left to arrive.
// heard is called for the headers and for each chunk of the body.
async function fetchWhole(path, signal, heard) {
  const reply = await fetch(path, {cache: "no-store", signal});
  heard();
  // A 5xx is what stands in front of a docket that cannot be reached.
  if (reply.status >= 500) throw Object.assign(new Error(`${path} answered ${reply.status}`), {status: reply.status});
  const listen = new TransformStream({
    transform(chunk, stream) {
      heard();
      stream.enqueue(chunk);
    },
  });
  return new Response(await new Response(reply.body.pipeThrough(listen)).blob(), reply);
}

const together = (paths, fetchOne) => Promise.all(paths.map(fetchOne));

async function inTurn(paths, fetchOne) {
  const files = [];
  for (const path of paths) files.push(await fetchOne(path));
  return files;
}

// The page and its files, all of one build. When docket refuses the page itself
// with a 4xx there is no set to keep, only that reply.
async function download(address, abort, gather) {
  let timer;
  const heard = () => {
    clearTimeout(timer);
    timer = setTimeout(() => abort.abort(new Error(`nothing arrived for ${silence} ms`)), silence);
  };
  heard();
  try {
    const files = await gather(pathsAt(address), (path) => fetchWhole(path, abort.signal, heard));
    const [page, app, style] = files;
    if (!page.ok) return {page};
    if (!app.ok || !style.ok) throw new Error(`/app.js answered ${app.status}, /style.css ${style.status}`);
    const builds = files.map(buildOf);
    // A reply with no build is not docket's page.
    if (!builds[0] || builds.some((build) => build !== builds[0])) {
      throw new Error(`the page files name the builds ${builds.join(", ")}`);
    }
    return {build: builds[0], page, app, style};
  } catch (err) {
    // Stops the other files' requests. The first reason given is kept and
    // thrown, as Chromium fails a half-read reply with "TypeError: Failed to
    // fetch" whatever the reason.
    abort.abort(err);
    throw abort.signal.reason;
  } finally {
    clearTimeout(timer);
  }
}

// The page's HTML with its files those of its own build, the view given and a
// new page id, as docket applies a change id once and the ids start with it.
// Throws when a text to rewrite is not there.
function rewrite(html, build, view) {
  const changes = [
    [/"\/app\.js"/, `"/app.js?build=${build}"`],
    [/"\/style\.css"/, `"/style.css?build=${build}"`],
    [/flags: \{page: "[^"]*"/, `flags: {page: "${crypto.randomUUID()}"`],
    [/view: "[^"]*"/, `view: "${view}"`],
  ];
  for (const [pattern, replacement] of changes) {
    if (!pattern.test(html)) throw new Error(`the page of build ${build} has no text ${pattern.source}`);
    html = html.replace(pattern, replacement);
  }
  return html;
}

// Replaces the kept set. The files go under their build's own addresses and the
// page last, so that putting the page is what replaces the set, all at once.
async function replaceKept({build, page, app, style}) {
  // A page that cannot be rewritten could not be handed out, so is not kept.
  rewrite(await page.clone().text(), build, views["/"]);
  const cache = await caches.open(cacheName);
  const kept = await cache.match("/");
  const replaced = kept && buildOf(kept);
  if (replaced === build) return;
  await cache.put(`/app.js?build=${build}`, app);
  await cache.put(`/style.css?build=${build}`, style);
  await cache.put("/", page.clone());
  // A page shown a moment ago may still be asking for the replaced files.
  for (const request of await cache.keys()) {
    const old = new URL(request.url).searchParams.get("build");
    if (old && old !== build && old !== replaced) await cache.delete(request);
  }
}

// A write that never ends must not hold back the sets after it, or the pages
// waiting for theirs. One given up cannot be stopped: it may still finish later,
// over a newer set, which is accepted.
async function replaceKeptInTime(files) {
  let timer;
  const late = new Promise((_, fail) => {
    const err = new Error(`build ${files.build} was not kept within ${writeLimit} ms`);
    timer = setTimeout(() => fail(err), writeLimit);
  });
  try {
    await Promise.race([replaceKept(files), late]);
  } finally {
    clearTimeout(timer);
  }
}

// One set is replaced at a time: each deletes the files of builds it does not
// know, so two at once could leave the kept page without its files.
let keeping = Promise.resolve();
function keep(files) {
  const replaced = keeping.then(() => replaceKeptInTime(files));
  // The caller gets a failure; the next in line goes on after it.
  keeping = replaced.catch(() => {});
  return replaced;
}

// The one download still going on behind a shown page, and whether a load has
// been turned away for it. A hung download holds three of the six connections a
// browser opens to docket and a hung install one more, so there is no second.
let behind = null;

// How a page kept in place of a download that failed so is said to be served.
// fetch fails with a TypeError when the network does.
function keptAfter(err) {
  if (err instanceof TypeError) return "kept-network-error";
  return err.status >= 500 ? "kept-5xx" : "kept-other";
}

// Docket's page from a download that has arrived, its set kept unless docket
// refused it, or keptAfter's word when the download failed.
async function freshPage(address, abort) {
  let files;
  try {
    files = await download(address, abort, together);
  } catch (err) {
    console.warn("cannot download the page", err);
    return keptAfter(err);
  }
  if (!files.page.ok) return files.page;
  // Another download behind is older, and must not replace this one.
  if (behind && behind.abort !== abort) {
    behind.abort.abort(new Error(`replaced by a newer download, of build ${files.build}`));
    behind = null;
  }
  try {
    await keep(files);
  } catch (err) {
    console.warn("cannot keep the page", err);
  }
  return files.page;
}

// Sees the download behind to its end. A reload turned away for it may have had
// a newer build, so one more download follows, however this one ended.
async function finishBehind(slot, fresh) {
  await fresh;
  while (behind === slot && slot.turnedAway) {
    slot.turnedAway = false;
    slot.abort = new AbortController();
    await freshPage("/", slot.abort);
  }
  if (behind === slot) behind = null;
}

// Lets a late download finish, unless an earlier one is still going on, so that
// repeated reloads on a slow connection let the first one finish.
function goOnBehind(event, address, abort, fresh) {
  if (behind) {
    abort.abort(new Error(`the reload of ${address} was turned away for an earlier download still going on`));
    behind.turnedAway = true;
  } else {
    behind = {abort, turnedAway: false};
    behind.done = finishBehind(behind, fresh);
  }
  event.waitUntil(behind.done);
}

// The page as handed out, rewritten for this load. A page from before it said
// how it was served has nothing to say it in.
async function handOut(page, view, served) {
  const html = rewrite(await page.text(), buildOf(page), view).replace(/served: "[^"]*"/, `served: "${served}"`);
  return new Response(html, page);
}

// A page fresh from docket. Its refusal, and a page that cannot be rewritten,
// are shown as they came: docket gives each page it serves an id of its own.
async function show(page, view) {
  if (!page.ok) return page;
  try {
    return await handOut(page.clone(), view, "worker");
  } catch (err) {
    console.warn("showing the page as docket served it", err);
    return page;
  }
}

// Docket's page if it arrives in time, else the kept one. With none kept there
// is nothing to show but what the browser makes of the request.
async function loadPage(event, address) {
  const view = views[address];
  const abort = new AbortController();
  const fresh = freshPage(address, abort);
  const late = new Promise((done) => setTimeout(done, patience));
  const inTime = await Promise.race([fresh, late]);
  if (inTime instanceof Response) return show(inTime, view);
  const kept = await caches.match("/", {cacheName});
  if (!kept) {
    const page = await fresh;
    return page instanceof Response ? show(page, view) : fetch(event.request);
  }
  // Undefined is a download still under way; a word is why one failed.
  if (inTime === undefined) goOnBehind(event, address, abort, fresh);
  return handOut(kept, view, inTime || "kept-late");
}

async function keptFile(request) {
  return (await caches.match(request, {cacheName})) || fetch(request);
}

// Every request but these is left to the browser. The worker sends the /api ones
// itself: an iPhone back in the installed app refuses the page's own until the
// app is started anew, while the worker's get through (dk-5lb.113). None is sent
// a second time here; the page does that, with the same change id.
self.addEventListener("fetch", (event) => {
  const {request} = event;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;
  if (url.pathname.startsWith("/api/")) {
    event.respondWith(fetch(request));
    return;
  }
  if (request.method !== "GET") return;
  if (request.mode === "navigate" && isPage(url)) {
    event.respondWith(loadPage(event, url.pathname));
  } else if (["/app.js", "/style.css"].includes(url.pathname) && url.searchParams.has("build")) {
    event.respondWith(keptFile(request));
  }
});

// A new worker keeps the page before it takes over, and does not wait for the
// open pages to close. It asks for one file at a time, so that a hung install
// holds one connection.
async function keepFirst() {
  const files = await download("/", new AbortController(), inTurn);
  if (!files.page.ok) throw new Error(`/ answered ${files.page.status}`);
  await keep(files);
  await self.skipWaiting();
}

self.addEventListener("install", (event) => {
  event.waitUntil(keepFirst());
});

// A page testing its connection asks for a sign of life, over a channel of its
// own, as any other message to the page is a pressed notification.
self.addEventListener("message", (event) => {
  if (event.data === "alive?") event.ports[0].postMessage("alive");
});

self.addEventListener("push", (event) => {
  // Only the message of a waiting session names a screen.
  const {title, body, screen} = event.data.json();
  event.waitUntil(self.registration.showNotification(title, {body, data: {screen}}));
});

// Brings docket up at Work for a waiting session, else at its threads.
async function openDocket(screen) {
  const windows = await self.clients.matchAll({type: "window", includeUncontrolled: true});
  if (windows.length > 0) {
    // The page goes there, whichever tab it was on.
    windows[0].postMessage(screen === "work" ? "work" : "threads");
    return windows[0].focus();
  }
  return self.clients.openWindow(screen === "work" ? "/work" : "/");
}

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  // A notification an older worker showed has no data.
  event.waitUntil(openDocket(event.notification.data?.screen));
});
