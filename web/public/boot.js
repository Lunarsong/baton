// Sets this browser's last look on <html> before anything paints (look step
// plan, section 2.5): data-theme and data-palette from localStorage's
// 'baton.theme' and 'baton.palette', the keys web/src/lib/look.ts writes,
// the one place they are named twice. A theme is taken only as dark or
// light, and a palette only in the shape of an id; otherwise index.html's
// own attributes stand, dark and slate, and a palette the build does not
// ship draws as the default. auth.session then applies the account's look.
// It is a classic script with a src, which the CSP's default-src 'self'
// allows, and runs as the page's head is read, before anything paints.
;(function () {
  try {
    var root = document.documentElement
    var theme = localStorage.getItem('baton.theme')
    var palette = localStorage.getItem('baton.palette')
    if (theme === 'dark' || theme === 'light') root.setAttribute('data-theme', theme)
    if (typeof palette === 'string' && /^[a-z][a-z0-9-]{0,31}$/.test(palette)) root.setAttribute('data-palette', palette)
  } catch (e) {
    // Storage can be off: the page keeps index.html's look.
  }
})()
