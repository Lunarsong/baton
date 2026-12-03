/*
 * The arc mock-ups' additions to ../blend/switcher.js, which every page
 * loads first and unchanged. Not part of Baton.
 *
 * - The Mock-up control lists the arc pages, not the blend's.
 * - It offers the two palettes Baton ships (R125): C Slate, the default, and
 *   B Graphite. A palette remembered from the blend's pages that these pages
 *   do not load is shown as Slate, and the control says so by choosing it.
 * - In the overview, each screen's preview is the page itself, scaled, in
 *   the palette and theme chosen here.
 *
 * Load it at the end of <head>, after switcher.js.
 */
(function () {
  'use strict';

  var PAGES = [
    ['index.html', 'Overview'],
    ['arcs.html', 'Arcs'],
    ['new-arc.html', 'New arc'],
    ['arc-shaping.html', 'An arc while it is shaped'],
    ['plan-review.html', 'Plan review'],
    ['plan-review-phone.html', 'Plan review on a phone'],
    ['arc-building.html', 'An arc while it is built'],
    ['arc-checking.html', 'Checking the outcome'],
    ['focus-change.html', 'Change focus'],
    ['focus-proposal.html', 'An agent’s focus proposal'],
    ['needs-me-phone.html', 'Needs me on a phone'],
    ['team-arcs-permission.html', 'Team, with the arcs permission'],
    ['arc-parent.html', 'A parent arc, paused'],
    ['arc-steps-compare.html', 'Arc steps']
  ];
  var SHIPPED = { c: true, b: true };

  function query() {
    var root = document.documentElement;
    return '?p=' + (root.getAttribute('data-palette') || 'c') + '&t=' + (root.getAttribute('data-theme') || 'light');
  }

  function refresh(ctl) {
    var links = ctl ? ctl.querySelectorAll('.mockctl-pages a[data-base]') : [];
    for (var i = 0; i < links.length; i++) links[i].setAttribute('href', links[i].getAttribute('data-base') + query());
    var frames = document.querySelectorAll('iframe[data-src]');
    for (var j = 0; j < frames.length; j++) {
      var want = frames[j].getAttribute('data-src') + query();
      if (frames[j].getAttribute('src') !== want) frames[j].setAttribute('src', want);
    }
  }

  // Each preview shows its page at the width it is drawn for, scaled to fit.
  function scalePreviews() {
    var boxes = document.querySelectorAll('.preview');
    for (var i = 0; i < boxes.length; i++) {
      var frame = boxes[i].querySelector('iframe');
      if (!frame) continue;
      var w = parseInt(frame.getAttribute('width'), 10) || 1440;
      boxes[i].style.setProperty('--scale', String(boxes[i].clientWidth / w));
    }
  }

  function setup() {
    var ctl = document.querySelector('.mockctl');
    if (ctl) {
      var inputs = ctl.querySelectorAll('input[name="mockctl-p"]');
      for (var i = 0; i < inputs.length; i++) {
        if (!SHIPPED[inputs[i].value]) inputs[i].parentNode.parentNode.removeChild(inputs[i].parentNode);
      }
      var groups = ctl.querySelectorAll('.mockctl-group');
      for (var g = 0; g < groups.length; g++) groups[g].parentNode.removeChild(groups[g]);

      var list = ctl.querySelector('.mockctl-pages');
      if (list) {
        while (list.firstChild) list.removeChild(list.firstChild);
        var here = window.location.pathname.split('/').pop() || 'index.html';
        for (var p = 0; p < PAGES.length; p++) {
          var li = document.createElement('li');
          var a = document.createElement('a');
          a.setAttribute('data-base', PAGES[p][0]);
          a.textContent = PAGES[p][1];
          if (PAGES[p][0] === here) a.setAttribute('aria-current', 'page');
          li.appendChild(a);
          list.appendChild(li);
        }
      }
      // After the switcher's own handler, which sits on the panel inside.
      ctl.addEventListener('change', function () { refresh(ctl); });

      if (!SHIPPED[document.documentElement.getAttribute('data-palette')]) {
        var slate = ctl.querySelector('input[name="mockctl-p"][value="c"]');
        if (slate) {
          slate.checked = true;
          slate.dispatchEvent(new Event('change', { bubbles: true }));
        }
      }
    }
    refresh(ctl);
    scalePreviews();
    window.addEventListener('resize', scalePreviews);
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', setup);
  else setup();
})();
