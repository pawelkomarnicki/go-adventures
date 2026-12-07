"use strict";

self.addEventListener("notificationclick", event => {
  event.notification.close();
  const url = new URL(event.notification.tag, self.location.origin).href;
  event.waitUntil((async () => {
    const windows = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
    const window = windows.find(client => client.url === url);
    if (window) return window.focus();
    return self.clients.openWindow(url);
  })());
});
