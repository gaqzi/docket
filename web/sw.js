// The service worker: it shows a pushed message and handles a press on it, and
// keeps nothing of the page.
self.addEventListener("push", (event) => {
  const {title, body} = event.data.json();
  event.waitUntil(self.registration.showNotification(title, {body}));
});

async function openDocket() {
  const windows = await self.clients.matchAll({type: "window", includeUncontrolled: true});
  if (windows.length > 0) {
    // The page shows its threads, whichever tab it was on.
    windows[0].postMessage("threads");
    return windows[0].focus();
  }
  return self.clients.openWindow("/");
}

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  event.waitUntil(openDocket());
});
