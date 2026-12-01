// The old dashboard registered a service worker here. This one replaces it
// and removes itself, so nothing stands between the page and Couchlog.
self.addEventListener('install', () => self.skipWaiting())
self.addEventListener('activate', (e) => e.waitUntil(self.registration.unregister()))
