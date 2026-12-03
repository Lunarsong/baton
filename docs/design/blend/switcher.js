/*
 * The mock-up's own control, shared by every page of the blend: which
 * palette and light or dark. The palettes are C Slate (the default) and
 * B Graphite; F Graphite Indigo, G Steel and D Slate Teal, the mixes of the
 * two, in the order of their accent from indigo to teal; and, for
 * reference, A Porcelain and warm as drawn.
 * It is not part of Baton and is drawn so it never reads as the app:
 * a dashed control in the system font, in the flow of the page at its end,
 * never floating over the app or above a scrim.
 *
 * The choice is remembered in this browser (localStorage) and can be set by
 * the address, so links and screenshots are exact: ?p=d&t=dark. The page
 * loads every palette; this script sets pal-<id> and t-light or t-dark (and
 * dark) on <html>, and the palette's scoped rules (.pal-a.t-dark) win.
 *
 * Load it in <head>, before the first paint. A page names where the control
 * goes with <body data-mock-host="...">: the end of that element, else the
 * end of the page. A host with data-mock-open starts with the control open.
 */
(function () {
  'use strict';

  // In the order the control lists them; a group's label comes before its
  // first palette.
  var PALETTES = [
    { id: 'c', name: 'C · Slate, the default' },
    { id: 'b', name: 'B · Graphite' },
    { id: 'f', name: 'F · Graphite Indigo', group: 'Mixes of Slate and Graphite' },
    { id: 'g', name: 'G · Steel', group: 'Mixes of Slate and Graphite' },
    { id: 'd', name: 'D · Slate Teal', group: 'Mixes of Slate and Graphite' },
    { id: 'a', name: 'A · Porcelain', group: 'Reference' },
    { id: 'warm', name: 'Warm as drawn', group: 'Reference' }
  ];
  var THEMES = [
    { id: 'light', name: 'Light' },
    { id: 'dark', name: 'Dark' }
  ];
  var PAGES = [
    { href: 'index.html', name: 'Overview' },
    { href: 'mixes.html', name: 'Slate, Graphite and the mixes' },
    { href: 'board.html', name: 'Board' },
    { href: 'board-peek.html', name: 'Board, a ticket open' },
    { href: 'board-states.html', name: 'Board, filtered, in lanes' },
    { href: 'ticket.html', name: 'Ticket' },
    { href: 'attach.html', name: 'Attachments on a ticket' },
    { href: 'decide.html', name: 'Decide' },
    { href: 'decision.html', name: 'A decision' },
    { href: 'decision-phone.html', name: 'Decide on a phone' },
    { href: 'decision-visuals.html', name: 'A design question' },
    { href: 'decision-visuals-phone.html', name: 'A design question on a phone' },
    { href: 'decision-pictures.html', name: 'Pictures on decisions' },
    { href: 'decision-pictures-phone.html', name: 'Pictures on decisions on a phone' },
    { href: 'lint.html', name: 'Lint and redaction' },
    { href: 'needed-paths.html', name: 'Paths someone needs' },
    { href: 'needed-paths-choices.html', name: 'Paths someone needs, the open choices' },
    { href: 'team.html', name: 'Team' },
    { href: 'team-permissions.html', name: 'Team, permissions of many connections' },
    { href: 'account.html', name: 'Your account' },
    // 2c's pages
    { href: 'needs.html', name: 'Needs me' },
    { href: 'needs-phone.html', name: 'Needs me on a phone' },
    { href: 'board-2c.html', name: 'Board, what waits' },
    { href: 'ticket-2c.html', name: 'Ticket, waits and items' },
    { href: 'decision-2c.html', name: 'A decision, Look first' },
    // Design documents
    { href: 'docs.html', name: 'Docs: design documents' },
    { href: 'doc.html', name: 'A design document' },
    { href: 'doc-proposal.html', name: 'A proposed edit to a document' },
    { href: 'doc-history.html', name: 'A document’s versions' },
    { href: 'doc-refs.html', name: 'References to update' },
    { href: 'design-docs-phone.html', name: 'Design documents on a phone' },
    // Replies
    { href: 'replies-compose.html', name: 'Replies: the composer' },
    { href: 'replies-mark.html', name: 'Replies: mark answered' },
    { href: 'replies-needs.html', name: 'Replies: Needs me in place' },
    { href: 'replies-done.html', name: 'Replies: done settles questions' },
    { href: 'replies-agent.html', name: 'Replies: the agent’s side' },
    { href: 'replies-phone.html', name: 'Replies on a phone' },
    // Adding an agent you already have to a workspace
    { href: 'add-agent-team.html', name: 'Add an agent: Team (Way A)' },
    { href: 'add-agent-detail.html', name: 'Add an agent: its row (Way B)' },
    { href: 'add-agent-create.html', name: 'Add an agent: new workspace (Way C)' },
    { href: 'add-agent-request.html', name: 'Add an agent: its request (Way D)' },
    { href: 'add-agent-enrol.html', name: 'Enrol an agent: the picker' },
    { href: 'add-agent-cli.html', name: 'Add an agent: the agent’s side' },
    { href: 'add-agent-choices.html', name: 'Add an agent: open choices' },
    // Ask
    { href: 'ask-choices.html', name: 'Ask: the open choices' },
    { href: 'ask-1.html', name: 'Ask, way 1: from anywhere, on a ticket' },
    { href: 'ask-2.html', name: 'Ask, way 2: a question ticket' },
    { href: 'ask-3.html', name: 'Ask, way 3: from Needs me' },
    // Approvals and progress
    { href: 'progress-choices.html', name: 'Approvals and progress: the open choices' },
    { href: 'progress-1.html', name: 'Approvals, way 1: who a ticket is for' },
    { href: 'progress-2.html', name: 'Approvals, way 2: technical work together' },
    { href: 'progress-3.html', name: 'Approvals, way 3: the arc' },
    { href: 'progress-view.html', name: 'Progress' }
  ];
  var KEY_P = 'baton-blend-palette';
  var KEY_T = 'baton-blend-theme';

  function valid(list, id) {
    for (var i = 0; i < list.length; i++) if (list[i].id === id) return id;
    return null;
  }
  function read(key) {
    try { return window.localStorage.getItem(key); } catch (e) { return null; }
  }
  function write(key, value) {
    try { window.localStorage.setItem(key, value); } catch (e) { /* private window: the address still carries it */ }
  }
  function param(name) {
    var m = new RegExp('[?&]' + name + '=([^&#]*)').exec(window.location.search);
    return m ? decodeURIComponent(m[1]) : null;
  }

  var fromUrlP = valid(PALETTES, param('p'));
  var fromUrlT = valid(THEMES, param('t'));
  var prefersDark = false;
  try { prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches; } catch (e) { /* none */ }
  var state = {
    p: fromUrlP || valid(PALETTES, read(KEY_P)) || 'c',
    t: fromUrlT || valid(THEMES, read(KEY_T)) || (prefersDark ? 'dark' : 'light')
  };
  if (fromUrlP) write(KEY_P, fromUrlP);
  if (fromUrlT) write(KEY_T, fromUrlT);

  function apply() {
    var root = document.documentElement;
    for (var i = 0; i < PALETTES.length; i++) root.classList.remove('pal-' + PALETTES[i].id);
    root.classList.remove('t-light', 't-dark', 'dark');
    root.classList.add('pal-' + state.p, 't-' + state.t);
    if (state.t === 'dark') root.classList.add('dark');
    root.setAttribute('data-palette', state.p);
    root.setAttribute('data-theme', state.t);
  }
  apply();

  function query() {
    return '?p=' + state.p + '&t=' + state.t;
  }

  var CSS = [
    '.mockctl{display:flex;flex-direction:column;align-items:center;gap:8px;margin:40px 16px 32px;font-family:system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;font-size:13px;line-height:18px;color:var(--text-muted)}',
    '[data-mock-slot] > .mockctl{align-items:flex-start;margin:16px 0 0}',
    '.mockctl *{box-sizing:border-box}',
    '.mockctl-toggle{display:inline-flex;align-items:center;gap:6px;min-height:32px;padding:0 10px;border:1px dashed var(--border-strong);border-radius:8px;background:transparent;color:var(--text-muted);font:inherit;font-weight:600;cursor:pointer}',
    '.mockctl-toggle:hover{color:var(--text)}',
    '.mockctl-toggle svg{width:14px;height:14px;fill:none;stroke:currentColor;stroke-width:1.6;stroke-linecap:round}',
    '.mockctl-panel{width:100%;max-width:420px;padding:12px;border:1px dashed var(--border-strong);border-radius:10px;background:transparent;color:var(--text)}',
    '.mockctl-panel[hidden]{display:none}',
    '.mockctl-panel p{margin:0 0 10px;color:var(--text-muted)}',
    '.mockctl-panel fieldset{margin:0 0 10px;padding:0;border:0}',
    '.mockctl-panel legend{margin-bottom:4px;padding:0;font-weight:600;color:var(--text)}',
    '.mockctl-opts{display:flex;flex-wrap:wrap;gap:4px}',
    '.mockctl-opts label{display:inline-flex;align-items:center;gap:5px;min-height:28px;padding:0 8px;border:1px solid var(--border);border-radius:6px;cursor:pointer}',
    '.mockctl-opts input{margin:0;accent-color:var(--text-muted)}',
    '.mockctl-group{flex-basis:100%;margin:6px 0 0;font-size:12px;font-weight:600;color:var(--text-muted)}',
    '.mockctl-opts label:has(input:checked){border-color:var(--border-strong);color:var(--text);font-weight:600}',
    '.mockctl-pages{display:grid;gap:2px;margin:0;padding:8px 0 0;border-top:1px dashed var(--border);list-style:none}',
    '.mockctl-pages a{display:flex;align-items:center;min-height:28px;padding:0 6px;border-radius:6px;color:var(--text);text-decoration:none}',
    '.mockctl-pages a:hover{background:var(--surface-2)}',
    '.mockctl-pages a[aria-current="page"]{font-weight:700}',
    '.mockctl-pages a[aria-current="page"]::after{content:"(this page)";margin-left:6px;font-weight:400;color:var(--text-muted)}',
    '@media (max-width:699px){',
    '.mockctl-toggle{min-height:44px;padding:0 14px}',
    '.mockctl-opts label,.mockctl-pages a{min-height:44px}',
    '}'
  ].join('\n');

  function el(tag, attrs, text) {
    var n = document.createElement(tag);
    if (attrs) for (var k in attrs) if (Object.prototype.hasOwnProperty.call(attrs, k)) n.setAttribute(k, attrs[k]);
    if (text) n.textContent = text;
    return n;
  }

  function group(legend, name, list, current) {
    var fs = el('fieldset');
    fs.appendChild(el('legend', null, legend));
    var box = el('div', { 'class': 'mockctl-opts' });
    var last = null;
    for (var i = 0; i < list.length; i++) {
      if (list[i].group && list[i].group !== last) box.appendChild(el('span', { 'class': 'mockctl-group' }, list[i].group));
      last = list[i].group || null;
      var lab = el('label');
      var input = el('input', { type: 'radio', name: name, value: list[i].id });
      if (list[i].id === current) input.checked = true;
      lab.appendChild(input);
      lab.appendChild(document.createTextNode(list[i].name));
      box.appendChild(lab);
    }
    fs.appendChild(box);
    return fs;
  }

  function build() {
    var style = el('style');
    style.textContent = CSS;
    document.head.appendChild(style);

    var here = window.location.pathname.split('/').pop() || 'index.html';
    var root = el('div', { 'class': 'mockctl', role: 'region', 'aria-label': 'Mock-up controls, not part of Baton' });
    var toggle = el('button', { type: 'button', 'class': 'mockctl-toggle', 'aria-expanded': 'false', 'aria-controls': 'mockctl-panel' });
    toggle.innerHTML = '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M2.5 4.5h11M2.5 11.5h11"/><circle cx="6" cy="4.5" r="1.6"/><circle cx="10" cy="11.5" r="1.6"/></svg>';
    toggle.appendChild(document.createTextNode('Mock-up'));
    var panel = el('div', { 'class': 'mockctl-panel', id: 'mockctl-panel', hidden: '' });
    panel.appendChild(el('p', null, 'The mock-up’s own controls, not part of Baton.'));
    panel.appendChild(group('Palette', 'mockctl-p', PALETTES, state.p));
    panel.appendChild(group('Theme', 'mockctl-t', THEMES, state.t));
    var pages = el('ul', { 'class': 'mockctl-pages', 'aria-label': 'Mock-up pages' });
    var links = [];
    for (var i = 0; i < PAGES.length; i++) {
      var li = el('li');
      var a = el('a', { href: PAGES[i].href + query() }, PAGES[i].name);
      if (PAGES[i].href === here) a.setAttribute('aria-current', 'page');
      a.setAttribute('data-base', PAGES[i].href);
      links.push(a);
      li.appendChild(a);
      pages.appendChild(li);
    }
    panel.appendChild(pages);
    root.appendChild(toggle);
    root.appendChild(panel);
    // In the flow at the end of the page, or of the element a page names
    // (<body data-mock-host=".sheet-body">), so it never covers the app.
    var hostSel = document.body.getAttribute('data-mock-host');
    var host = (hostSel && document.querySelector(hostSel)) || document.body;
    host.appendChild(root);

    function setOpen(open) {
      toggle.setAttribute('aria-expanded', open ? 'true' : 'false');
      if (open) panel.removeAttribute('hidden'); else panel.setAttribute('hidden', '');
    }
    if (host.hasAttribute('data-mock-open')) setOpen(true);
    toggle.addEventListener('click', function () { setOpen(panel.hasAttribute('hidden')); });
    panel.addEventListener('change', function (e) {
      var t = e.target;
      if (t.name === 'mockctl-p' && valid(PALETTES, t.value)) { state.p = t.value; write(KEY_P, state.p); }
      if (t.name === 'mockctl-t' && valid(THEMES, t.value)) { state.t = t.value; write(KEY_T, state.t); }
      apply();
      for (var j = 0; j < links.length; j++) links[j].setAttribute('href', links[j].getAttribute('data-base') + query());
      try { window.history.replaceState(null, '', query() + window.location.hash); } catch (err) { /* file:// in some browsers */ }
    });
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', build);
  else build();
})();
