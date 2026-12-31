// Serves the stage, the dashboard built in this repository (with mock.js in
// place of its server) and the pictures, on this computer only.
import http from 'http'; import fs from 'fs'; import path from 'path'
const here = import.meta.dirname, root = path.resolve(here, '../..'), work = process.env.VIDEO_DIR
const dist = root + '/misalatv/internal/web/dist'
const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml', '.png': 'image/png', '.jpg': 'image/jpeg', '.woff2': 'font/woff2', '.json': 'application/json' }
http.createServer((q, r) => {
  const p = path.posix.normalize(decodeURIComponent(new URL(q.url, 'http://x').pathname))
  const f = p === '/stage' ? work + '/stage.html' : p === '/mock.js' ? here + p : p === '/logos.js' || p.startsWith('/img/') ? work + p
    : p === '/inter.woff2' ? root + '/site/fonts/inter.woff2' : dist + (p === '/' ? '/index.html' : p)
  if (!fs.existsSync(f)) { r.writeHead(404); return r.end() }
  let b = fs.readFileSync(f)
  if (p === '/') b = b.toString().replace('<head>', '<head><script src="/mock.js"></script>')
  r.writeHead(200, { 'Content-Type': types[path.extname(f)] ?? 'text/html' }); r.end(b)
}).listen(8799, '127.0.0.1')
