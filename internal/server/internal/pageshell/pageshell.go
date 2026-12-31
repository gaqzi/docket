// Package pageshell holds the HTML that starts the page, and makes the id of
// the page files that the shell and each board reply carry.
package pageshell

import (
	"crypto/sha256"
	"fmt"
)

// Template is the shell, a format of the head links, the page id, the report,
// the server's commit, the page build id and the view. web/sw.js rewrites the
// page id, the view and the links to app.js and style.css in every page it
// hands out, fresh from docket or kept, and does not keep a page where one is
// missing. It also rewrites the text saying how the page was served, and keeps a
// page without it.
const Template = `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>docket</title>
%s</head>
<body>
<div id="app"></div>
<script src="/app.js"></script>
<script>
// The page's changes not yet sent, kept for a reload. Each write reads the key
// again and touches only its own entry, so that two tabs never drop each
// other's. Storage that is blocked or full leaves the page working.
const unsentKey = "docket.unsent";
function readUnsent() {
  try {
    return localStorage.getItem(unsentKey);
  } catch (err) {
    console.warn("cannot read " + unsentKey, err);
    return null;
  }
}
function writeUnsent(write) {
  let held;
  try {
    held = JSON.parse(readUnsent());
  } catch (err) {
    console.warn("replacing unreadable " + unsentKey, err);
  }
  if (!Array.isArray(held)) held = [];
  const id = write.remove || (write.add || write.replace).id;
  const at = held.findIndex((change) => change && change.id === id);
  if (write.add) held.push(write.add);
  else if (at < 0) return;
  else if (write.replace) held[at] = write.replace;
  else held.splice(at, 1);
  try {
    localStorage.setItem(unsentKey, JSON.stringify(held));
  } catch (err) {
    console.warn("cannot write " + unsentKey, err);
  }
}
// The record of how the last loads got through to docket. Elm keeps the rules
// of what a load holds. The shell writes a load into the kept text in one step,
// so that no other tab's write comes between its read and its write. Only the
// entry of a hide or a Reload press is added to a load by the shell itself.
const connectionKey = "docket.connection";
function readConnection() {
  try {
    return localStorage.getItem(connectionKey);
  } catch (err) {
    console.warn("cannot read " + connectionKey, err);
    return null;
  }
}
// Puts the load last in the text, in place of its page's own, and keeps the
// result: 8 loads are kept, as Elm keeps them.
function writeLoad(load, text = readConnection()) {
  let loads;
  try {
    loads = JSON.parse(text);
  } catch (err) {
    console.warn("replacing unreadable " + connectionKey, err);
  }
  if (!Array.isArray(loads)) loads = [];
  const others = loads.filter((other) => other && other.page !== load.page);
  try {
    localStorage.setItem(connectionKey, JSON.stringify([...others, load].slice(-8)));
  } catch (err) {
    console.warn("cannot write " + connectionKey, err);
  }
}
// The page id of this load, once Elm has had it stored: a page with no record
// never writes.
let ownPage = null;
// The entry the shell last put, until Elm sends a load holding it.
let entryElmLacks = null;
function holdsEntry(load, {event, at}) {
  return load.entries.some((entry) => entry[event] === at);
}
// start.tidied is the kept text as Elm tidied it, from start.was. It is built on
// only while storage still holds that, as another tab may have written since.
function storeConnection({load, start}) {
  ownPage = load.page;
  // A load without the entry was made before it, and would undo it.
  if (entryElmLacks && !holdsEntry(load, entryElmLacks)) return;
  entryElmLacks = null;
  if (start && readConnection() === start.was) writeLoad(load, start.tidied);
  else writeLoad(load);
}
// Adds the entry to this load's kept text, within the event: 20 entries are
// kept, as Elm keeps them. Text that cannot be read or lacks this load is left
// alone.
function putEntry(event, at) {
  if (ownPage === null) return;
  let own;
  try {
    own = JSON.parse(readConnection()).find((load) => load && load.page === ownPage);
    own.entries = [...own.entries, {[event]: at}].slice(-20);
  } catch (err) {
    console.warn("cannot add " + event + " to " + connectionKey, err);
    return;
  }
  writeLoad(own);
  entryElmLacks = {event, at};
}
function navigationType() {
  const navigation = performance.getEntriesByType("navigation")[0];
  const type = navigation && navigation.type;
  return ["navigate", "reload", "back_forward"].includes(type) ? type : "other";
}
// A sign of life from the service worker; none within 10 s counts as none.
function askWorker(alive) {
  const worker = "serviceWorker" in navigator && navigator.serviceWorker.controller;
  if (!worker) return;
  const channel = new MessageChannel();
  const late = setTimeout(() => channel.port1.close(), 10000);
  channel.port1.onmessage = () => {
    clearTimeout(late);
    channel.port1.close();
    alive();
  };
  worker.postMessage("alive?", [channel.port2]);
}
// Sends each finding as it happens. The fetch without credentials is the other
// route: the page sends it itself, while its worker, if it has one, sends the
// checks, and Chromium uses another connection for it.
function testConnection(run) {
  const found = (finding) => app.ports.connectionTested.send({run, ...finding});
  if (!navigator.onLine) found({offline: true});
  askWorker(() => found({worker: true}));
  fetch("/manifest.webmanifest", {cache: "no-store", credentials: "omit", signal: AbortSignal.timeout(10000)})
    .then((reply) => {
      found({other: Date.now(), status: reply.status});
    })
    .catch((err) => console.warn("no answer on the other route", err));
}
// The reports not yet filed, files and saved page included, kept for a
// reload. A report that blocked or full storage would not take is held for this
// load only.
const reportStoreName = "docket-reports";
const unstored = new Map();
function inReportStore(mode, run) {
  return new Promise((done, fail) => {
    const open = indexedDB.open(reportStoreName);
    open.onupgradeneeded = () => open.result.createObjectStore(reportStoreName, {keyPath: "id"});
    open.onerror = () => fail(open.error);
    open.onsuccess = () => {
      const db = open.result;
      // A throw here would not reject the promise by itself, and every later
      // operation would wait for it.
      try {
        const transaction = db.transaction(reportStoreName, mode);
        const request = run(transaction.objectStore(reportStoreName));
        transaction.oncomplete = () => { db.close(); done(request.result); };
        transaction.onabort = () => { db.close(); fail(transaction.error); };
      } catch (err) {
        db.close();
        fail(err);
      }
    };
  });
}
async function listReports() {
  let held = [];
  try {
    held = await inReportStore("readonly", (store) => store.getAll());
  } catch (err) {
    console.warn("cannot list " + reportStoreName, err);
  }
  const reports = held.concat(Array.from(unstored.values())).sort((a, b) => a.at - b.at);
  return {listed: reports.map((r) => ({id: r.id, text: r.text, files: r.files.map((f) => f.name)}))};
}
async function readReport(id) {
  let record = unstored.get(id);
  try {
    record = record || await inReportStore("readonly", (store) => store.get(id));
  } catch (err) {
    console.warn("cannot read report " + id, err);
    return {read: {id, unread: true}};
  }
  if (!record) return {read: {id, gone: true}};
  return {read: {id, found: {page: record.page, refPage: record.refPage, files: record.files}}};
}
// When the report was first stored, which orders the list after a reload.
async function storedAt(id) {
  try {
    const held = unstored.get(id) || await inReportStore("readonly", (store) => store.get(id));
    if (held) return held.at;
  } catch (err) {
    console.warn("cannot read report " + id, err);
  }
  return Date.now();
}
async function putReport(report) {
  const record = {...report, at: await storedAt(report.id)};
  try {
    await inReportStore("readwrite", (store) => store.put(record));
    unstored.delete(record.id);
  } catch (err) {
    console.warn("cannot store report " + record.id, err);
    unstored.set(record.id, record);
  }
}
async function removeReport(id) {
  unstored.delete(id);
  try {
    await inReportStore("readwrite", (store) => store.delete(id));
  } catch (err) {
    console.warn("cannot remove report " + id, err);
  }
}
async function runReportOperation(operation) {
  if (operation.put) await putReport(operation.put);
  else if (operation.remove) await removeReport(operation.remove);
  else if (operation.read) app.ports.reportStored.send(await readReport(operation.read));
  else app.ports.reportStored.send(await listReports());
}
// One operation at a time, in the order the page asked for them.
let reportOperations = Promise.resolve();
function runReportStore(operations) {
  for (const operation of operations) {
    reportOperations = reportOperations
      .then(() => runReportOperation(operation))
      .catch((err) => console.warn("report storage operation failed", err));
  }
}
// Web push, which Elm cannot reach: the page asks to turn it on or off and is
// told what the browser did.
const webPush = window.isSecureContext && "serviceWorker" in navigator && "PushManager" in window && "Notification" in window;
async function pushManager() {
  return (await navigator.serviceWorker.ready).pushManager;
}
async function findPush() {
  if (!webPush) return {found: null};
  await navigator.serviceWorker.register("/sw.js");
  const held = await (await pushManager()).getSubscription();
  return {found: {blocked: Notification.permission === "denied", subscription: held && held.toJSON()}};
}
async function turnOnPush(key) {
  // Asked before anything is awaited: an iPhone asks only inside the press.
  const permission = await Notification.requestPermission();
  if (permission === "denied") return findPush();
  if (permission !== "granted") return null;
  const manager = await pushManager();
  const held = await manager.getSubscription();
  if (held) await held.unsubscribe();
  const bytes = atob(key.replace(/-/g, "+").replace(/_/g, "/"));
  const applicationServerKey = Uint8Array.from(bytes, (c) => c.charCodeAt(0));
  const made = await manager.subscribe({userVisibleOnly: true, applicationServerKey});
  return {turnedOn: made.toJSON()};
}
async function turnOffPush() {
  const held = await (await pushManager()).getSubscription();
  if (!held) return findPush();
  const ended = held.toJSON();
  await held.unsubscribe();
  return {turnedOff: ended};
}
// Lets go of the focus, so that focus found later is one the owner moved.
function releaseFocus() {
  document.activeElement.blur();
}
// Focus for what is drawn after the page asked: Elm draws in the next animation
// frame, which it asks for before this runs. Focus that has left the page's body
// is the owner's, and stays.
function focusUnmoved(id) {
  requestAnimationFrame(() => {
    const held = document.activeElement;
    if (held !== document.body) return;
    const wanted = document.getElementById(id);
    if (wanted) wanted.focus();
  });
}
// Focus with the text selected for a field drawn after the page asked, a frame
// later as focusUnmoved's is.
function selectFocus(id) {
  requestAnimationFrame(() => {
    const wanted = document.getElementById(id);
    if (!wanted) return;
    wanted.focus();
    wanted.select();
  });
}
// The cursor leaves the text box it is in, as a press on a button would have
// taken it; focus on anything else stays.
function leaveBox() {
  const held = document.activeElement;
  if (held && held.matches("input, textarea")) held.blur();
}
// The page holds the entry being read itself, with the feed's scroll anchoring
// off, as some browsers have none. The old entries are still drawn here; the
// frame asked for runs after Elm's draw. The first one still there that reached
// below the bar moves on screen only by what the owner scrolled in between, or
// goes under the bar when it started below the window.
let feedHeld = false;
function holdFeed() {
  // Nothing is drawn while a correction waits for its frame, so its measure
  // still holds, and a second correction would move the page twice.
  if (feedHeld) return;
  const drawn = Array.from(document.querySelectorAll('[data-piece="feed-entry"]'), (entry) => {
    const {top, bottom} = entry.getBoundingClientRect();
    return {entry, top, bottom, at: window.scrollY};
  });
  if (drawn.length === 0) return;
  const barBottom = document.getElementById("bar").getBoundingClientRect().bottom;
  feedHeld = true;
  requestAnimationFrame(() => {
    feedHeld = false;
    const read = drawn.find(({entry, bottom}) => entry.isConnected && bottom > barBottom);
    if (!read) return;
    const top = read.entry.getBoundingClientRect().top;
    // How far the draw moved the entry within the page.
    const moved = top + window.scrollY - (read.top + read.at);
    // Scrolling anyway would cancel a smooth scroll.
    if (Math.abs(moved) < 1) return;
    if (read.top >= window.innerHeight) {
      window.scrollBy({top: top - barBottom, behavior: "instant"});
      return;
    }
    // A draw that leaves the page shorter than the old scroll has had the
    // browser clamp it already, so the move counts from the old one.
    const end = document.documentElement.scrollHeight - window.innerHeight;
    const from = read.at > end ? read.at : window.scrollY;
    window.scrollTo({top: from + moved, behavior: "instant"});
  });
}
function reportPush(done) {
  done
    .then((report) => report && app.ports.pushReported.send(report))
    .catch((err) => console.warn("web push failed", err));
}
// The glide to a card is the browser's smooth scroll. A touch and a press on the
// page's scroll bar stop one, and the owner's wheel is taken over while one is
// under way. glidingTo is where a glide under way ends.
let glidingTo = null;
function endGlide() {
  glidingTo = null;
  window.removeEventListener("wheel", wheelDuringGlide);
}
function glidedThere() {
  if (glidingTo !== null && Math.abs(window.scrollY - glidingTo) < 1) endGlide();
}
function stopGlide() {
  if (glidingTo === null) return;
  endGlide();
  window.scrollTo({top: window.scrollY, behavior: "instant"});
}
// Whether an element between the target and the page has a scroll of its own
// that can move the way the wheel turns.
function scrollsItself(target, dx, dy) {
  const canMove = (overflow, at, size, shown, delta) =>
    (overflow === "auto" || overflow === "scroll") && ((delta < 0 && at > 0) || (delta > 0 && at + shown < size - 1));
  for (let el = target; el && el !== document.body && el !== document.documentElement; el = el.parentElement) {
    const style = getComputedStyle(el);
    if (canMove(style.overflowY, el.scrollTop, el.scrollHeight, el.clientHeight, dy)) return true;
    if (canMove(style.overflowX, el.scrollLeft, el.scrollWidth, el.clientWidth, dx)) return true;
  }
  return false;
}
// The pixels in one unit of a wheel event's delta: a pixel, a line or a page.
function wheelUnit(mode) {
  if (mode === WheelEvent.DOM_DELTA_LINE) return 40;
  if (mode === WheelEvent.DOM_DELTA_PAGE) return window.innerHeight;
  return 1;
}
// Chromium drops a wheel notch that lands during a smooth scroll, so the page is
// scrolled by it here. A zoom and an element's own scroll are the browser's.
function wheelDuringGlide(e) {
  if (e.ctrlKey || scrollsItself(e.target, e.deltaX, e.deltaY)) return;
  e.preventDefault();
  stopGlide();
  const unit = wheelUnit(e.deltaMode);
  window.scrollBy({left: e.deltaX * unit, top: e.deltaY * unit, behavior: "instant"});
}
function glide(y) {
  if (y === null) return stopGlide();
  const still = matchMedia("(prefers-reduced-motion: reduce)").matches;
  if (!still) {
    // The page scrolls no further than its end.
    glidingTo = Math.min(y, document.documentElement.scrollHeight - window.innerHeight);
    window.addEventListener("wheel", wheelDuringGlide, {passive: false});
    glidedThere();
  } else endGlide();
  window.scrollTo({top: y, behavior: still ? "instant" : "smooth"});
}
window.addEventListener("scroll", glidedThere, {passive: true});
window.addEventListener("touchstart", stopGlide, {passive: true});
window.addEventListener("pointerdown", (e) => {
  if (e.clientX >= document.documentElement.clientWidth) stopGlide();
}, {passive: true});
// Elm sends one port message per timer tick after each of its updates, too late
// for a page about to be frozen or loaded anew. So a change of visibility and a
// press on Reload are heard here ahead of every other listener, and a hide and a
// press are put in the kept text at once. Elm is told of all three.
function seePageEvent(event) {
  const at = Date.now();
  if (event !== "shown") putEntry(event, at);
  app.ports.pageEventSeen.send({event, at});
}
window.addEventListener("visibilitychange", () => seePageEvent(document.hidden ? "hidden" : "shown"), {capture: true});
window.addEventListener("click", (e) => {
  if (e.target.closest("[data-reload]")) seePageEvent("reload");
}, {capture: true});
// Close tab asks nothing, and can be drawn under a finger already down, so a
// pointer's click reaches it only when the press began on it. A key's click
// (detail 0) has no press. A click with no press before it, as a screen reader
// may give, is let through; so each click forgets its press.
let pressedOn = null;
window.addEventListener("pointerdown", (e) => {
  pressedOn = e.target;
}, {capture: true, passive: true});
window.addEventListener("click", (e) => {
  if (e.detail === 0) return;
  const close = e.target.closest('[data-piece="work-session"] [data-part="close"]');
  if (close && pressedOn && !close.contains(pressedOn)) e.stopPropagation();
  pressedOn = null;
}, {capture: true});
// A click outside an open bead closes it. It is heard in the capture phase, as
// options and links keep their clicks to themselves. A press that began inside
// is not such a click, wherever it was let go; a key's click (detail 0) has no
// press. The page listens only while a bead is open.
const keepsBeadOpen = '[data-piece="bead-panel"], [data-piece="report-box"], [data-piece="report-button"]';
let pressKeepsBeadOpen = false;
window.addEventListener("pointerdown", (e) => {
  pressKeepsBeadOpen = e.target.closest(keepsBeadOpen) !== null;
}, {capture: true, passive: true});
window.addEventListener("click", (e) => {
  if (e.target.closest(keepsBeadOpen) || (e.detail > 0 && pressKeepsBeadOpen)) return;
  app.ports.clickedOutsideBead.send(null);
}, {capture: true});
// The width the owner dragged the modal of a bead or a file to, one for both,
// kept for this browser. The browser itself resizes the modal, by its CSS, and
// writes the width on the element; once the drag ends it moves to the page, so
// that the next modal has it too.
const modalWidthKey = "docket.modal-width";
function showModalWidth(width) {
  if (Number.isFinite(width) && width > 0) document.documentElement.style.setProperty("--modal-width", width + "px");
}
try {
  showModalWidth(Number(localStorage.getItem(modalWidthKey)));
} catch (err) {
  console.warn("cannot read " + modalWidthKey, err);
}
window.addEventListener("pointerup", () => {
  const modal = document.querySelector(".bead-panel, .file-panel");
  if (!modal || !modal.style.width) return;
  // What is drawn, as the drag may have gone past the widest or the narrowest.
  const {width} = modal.getBoundingClientRect();
  modal.style.width = "";
  showModalWidth(width);
  try {
    localStorage.setItem(modalWidthKey, String(width));
  } catch (err) {
    console.warn("cannot write " + modalWidthKey, err);
  }
}, {capture: true, passive: true});
// Docket takes an empty report for none.
const onReport = () => Boolean(new URLSearchParams(location.search).get("report"));
// A report and the style guide keep no record, and read none. This must match
// startsFromStorage in Flags.elm: a page that keeps a record but is given no kept
// text here starts without its earlier loads, and nothing says so.
const keepsRecord = !onReport() && location.pathname !== "/_internal/style-guide/";
const app = Elm.Main.init({node: document.getElementById("app"), flags: {page: %s, report: %s, pageCommit: %s, pageBuild: "%s", view: "%s", project: trendsAsked().project, day: trendsAsked().day, connection: {kept: keepsRecord ? readConnection() : null, at: Date.now(), how: navigationType(), served: "docket"}, unsent: readUnsent(), touch: matchMedia("not ((hover: hover) and (pointer: fine))").matches}});
app.ports.storeConnection.subscribe(storeConnection);
app.ports.testConnection.subscribe(testConnection);
app.ports.storeUnsent.subscribe(writeUnsent);
app.ports.reportStore.subscribe(runReportStore);
app.ports.glide.subscribe(glide);
app.ports.focusUnmoved.subscribe(focusUnmoved);
app.ports.releaseFocus.subscribe(releaseFocus);
app.ports.selectFocus.subscribe(selectFocus);
app.ports.leaveBox.subscribe(leaveBox);
app.ports.holdFeed.subscribe(holdFeed);
app.ports.push.subscribe((ask) => reportPush(ask.on ? turnOnPush(ask.on) : turnOffPush()));
reportPush(findPush());
// Each tab has its own address and keeps the scroll position it was left at,
// across a reload too. A report's address is no tab's.
const scrollStoreName = "docket-scroll";
// The history entry of a report left by a tab says which screen it showed.
const screenPaths = {board: "/", work: "/work", backlog: "/backlog", feed: "/feed", trends: "/trends"};
const screenAt = () => (history.state && history.state.screen) ||
  Object.keys(screenPaths).find((screen) => screenPaths[screen] === location.pathname) || "board";
// The project and the day the address names, which Trends shows.
function trendsAsked() {
  const query = new URLSearchParams(location.search);
  return {project: query.get("project") || null, day: query.get("day") || null};
}
function readScroll() {
  try {
    return JSON.parse(sessionStorage.getItem(scrollStoreName)) || {};
  } catch (err) {
    console.warn("cannot read " + scrollStoreName, err);
    return {};
  }
}
const leftAt = readScroll();
let shown = screenAt();
// The screens whose content has been read, and so can be scrolled.
const readScreens = new Set();
// The shown screen's position, held until that screen's first read.
let held = null;
// One attempt, after the page's next draw, which Elm has asked for already.
function scrollOnceDrawn(y) {
  requestAnimationFrame(() => window.scrollTo(0, y));
}
function returnTo(screen) {
  const y = leftAt[screen] || 0;
  held = readScreens.has(screen) ? null : y;
  if (held === null) scrollOnceDrawn(y);
}
// The screens that draw each content the page reads.
const screensDrawing = {board: ["board", "work", "feed"], backlog: ["backlog"], trends: ["trends"]};
app.ports.screenRead.subscribe((content) => {
  const screens = screensDrawing[content];
  screens.forEach((screen) => readScreens.add(screen));
  if (!screens.includes(shown) || held === null) return;
  scrollOnceDrawn(held);
  held = null;
});
const position = () => held === null ? window.scrollY : held;
// The browser restores an entry itself until a tab switch has set it to manual.
if (history.scrollRestoration === "manual" && !onReport()) returnTo(shown);
window.addEventListener("pagehide", () => {
  if (onReport()) return;
  leftAt[shown] = position();
  try {
    sessionStorage.setItem(scrollStoreName, JSON.stringify(leftAt));
  } catch (err) {
    console.warn("cannot store " + scrollStoreName, err);
  }
});
// Back and Forward have already set the address, which must then be left alone.
let popping = false;
app.ports.showScreen.subscribe(({from, to, fromTop, query}) => {
  // The screen left is still drawn here. A glide on it ends where it has got to.
  stopGlide();
  leftAt[from] = position();
  shown = to;
  history.scrollRestoration = "manual";
  const path = screenPaths[to] + query;
  if (!popping && location.pathname + location.search !== path) {
    history.replaceState({screen: from}, "");
    history.pushState(null, "", path);
  }
  if (!fromTop) return returnTo(to);
  // At once, not in a later frame: what Elm scrolls to on the new screen is
  // then sure to come after.
  held = null;
  window.scrollTo(0, 0);
});
window.addEventListener("popstate", () => {
  popping = true;
  // Elm runs showScreen before send returns.
  app.ports.screenAsked.send({screen: screenAt(), ...trendsAsked()});
  popping = false;
});
// The service worker posts only for a pressed notification: "work" or "threads".
if ("serviceWorker" in navigator) navigator.serviceWorker.addEventListener("message", (event) => app.ports.screenAsked.send({screen: event.data === "work" ? "work" : "board", project: null, day: null}));
</script>
</body>
</html>
`

// BoardHead links what the board shell loads and what a phone installs it
// from.
const BoardHead = `<link rel="stylesheet" href="/style.css">
<link rel="manifest" href="/manifest.webmanifest">
<link rel="apple-touch-icon" href="/icon-180.png">
`

// BuildID is the id of the page files: a hash of their content, so it changes
// when one of them does and not with the Go build.
func BuildID(shell, head string, app, style []byte) string {
	h := sha256.New()
	for _, file := range [][]byte{[]byte(shell), []byte(head), app, style} {
		sum := sha256.Sum256(file)
		h.Write(sum[:])
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
