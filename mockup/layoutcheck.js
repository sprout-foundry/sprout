(function (phone) {
  // Layout faults on the shown screen that a person would point out, each
  // with what to change.
  var out = [];
  var W = window.innerWidth;
  var H = window.innerHeight;
  function lead(text) {
    return phone ? 'On a phone ' + text : text.charAt(0).toUpperCase() + text.slice(1);
  }
  function say(kind, text) {
    out.push({ kind: kind, text: text });
  }
  function shown(el) {
    var s = getComputedStyle(el);
    if (s.display === 'none' || s.visibility === 'hidden' || Number(s.opacity) === 0) return false;
    var r = el.getBoundingClientRect();
    return r.width > 0 && r.height > 0;
  }
  function label(el) {
    var t = (el.innerText || el.getAttribute('aria-label') || el.getAttribute('data-label') || '').replace(/\s+/g, ' ').trim();
    return t.length > 40 ? t.slice(0, 40) + '…' : t;
  }
  function quoted(list) {
    return list.map(function (el) {
      return '“' + label(el) + '”';
    }).join(', ');
  }
  function textBox(el) {
    var r = document.createRange();
    r.selectNodeContents(el);
    return r.getBoundingClientRect();
  }
  function scrolled(el) {
    for (var n = el.parentElement; n && n !== document.body; n = n.parentElement) {
      if (/auto|scroll|hidden|clip/.test(getComputedStyle(n).overflowX) && n.scrollWidth > n.clientWidth + 1) return true;
    }
    return false;
  }
  function ownText(el) {
    for (var n = el.firstChild; n; n = n.nextSibling) {
      if (n.nodeType === 3 && n.nodeValue.trim().length > 1) return true;
    }
    return false;
  }

  var screen = document.querySelector('[data-screen].is-shown') || document.querySelector('[data-screen]') || document.body;
  if (!(document.body.innerText || '').trim() || !shown(screen)) {
    say('blank',
      (phone ? 'On a phone the screen shows nothing' : 'The screen shows nothing') +
      ': the page’s own CSS or markup hides it (the kit shows one screen at a time; write no CSS that hides screens).');
    return JSON.stringify(out);
  }

  var bar = [].slice.call(document.querySelectorAll('header, nav')).filter(function (el) {
    return shown(el) && el.getBoundingClientRect().top < 200 && !el.parentElement.closest('header, nav') && !el.closest('aside, .sidebar');
  })[0];
  if (bar && !phone) {
    var items = [].slice.call(bar.querySelectorAll('a, button')).filter(function (el) {
      return shown(el) && !el.parentElement.closest('a, button');
    });
    var rows = [];
    items.forEach(function (el) {
      var r = el.getBoundingClientRect();
      var mid = r.top + r.height / 2;
      var row = rows.filter(function (x) {
        return Math.abs(x.mid - mid) < Math.max(12, r.height / 2);
      })[0];
      if (row) row.items.push(el);
      else rows.push({ mid: mid, items: [el] });
    });
    rows.sort(function (a, b) {
      return a.mid - b.mid;
    });
    var bb = bar.getBoundingClientRect();
    var centred = function (row) {
      var l = Infinity, r = -Infinity;
      row.items.forEach(function (el) {
        var b = el.getBoundingClientRect();
        l = Math.min(l, b.left);
        r = Math.max(r, b.right);
      });
      return Math.abs((l + r) / 2 - (bb.left + bb.right) / 2) < 16;
    };
    var masthead = rows.length === 2 && rows[0].items.length === 1 && rows.every(centred);
    if (rows.length > 1 && !masthead) {
      say('menu_rows',
        'The top menu sits on ' + rows.length + ' rows at laptop width (' +
        rows.map(function (r) {
          return r.items.map(label).filter(Boolean).join(', ');
        }).join(' / ') + '): keep the name and its links on one row.');
    }
  }

  var wide = document.documentElement.scrollWidth - W;
  if (wide > 2) {
    var culprit = null;
    [].slice.call(document.body.querySelectorAll('*')).forEach(function (el) {
      if (!shown(el) || scrolled(el)) return;
      var r = el.getBoundingClientRect();
      if (r.right > W + 2 && (!culprit || culprit.contains(el))) culprit = el;
    });
    var what = culprit ? label(culprit) : '';
    say('too_wide',
      (phone ? 'On a phone the page is ' : 'The page is ') + wide + 'px wider than the window' +
      (what ? ' (“' + what + '” sticks out)' : '') + ': nothing should stick out sideways.');
  }

  var all = [].slice.call(document.body.querySelectorAll('*')).slice(0, 5000);
  var texts = all.filter(function (el) {
    return ownText(el) && !el.closest('script, style, svg, noscript, [aria-hidden="true"]') && shown(el);
  });

  var low = document.querySelectorAll('[data-screen]').length > 1 && screen.getBoundingClientRect().top + window.scrollY > H;
  if (low) {
    say('screen_low', lead('the “' + screen.getAttribute('data-screen') + '” screen starts ' + Math.round(screen.getBoundingClientRect().top + window.scrollY) +
      'px down: everything outside the screens shows above it on every screen. Put each screen’s content inside its own `data-screen`, and leave only the nav and footer outside.'));
  }
  var head = [].slice.call(document.querySelectorAll('h1, .display')).filter(shown)[0];
  if (head && !low) {
    var hb = textBox(head);
    if (hb.left < -2 || hb.right > W + 2) {
      say('headline_off', lead('the headline “' + label(head) + '” runs past the side of the window: something beside it is wider than its column, so it pushes the words out.'));
    } else if (hb.top + window.scrollY > H) {
      say('headline_low', lead('the headline “' + label(head) + '” starts ' + Math.round(hb.top + window.scrollY) +
        'px down, below the first screen, so the first thing seen is no words at all: keep the headline in the first screen (a picture beside it, or a shorter one above it).'));
    }
  }

  var moving = function (el) {
    for (var n = el; n && n !== document.body; n = n.parentElement) {
      if (getComputedStyle(n).animationName !== 'none') return true;
    }
    return false;
  };
  var edge = texts.filter(function (el) {
    var b = textBox(el);
    return b.width > 0 && b.right > 0 && b.left < W && (b.left < 6 || b.right > W - 6) && !moving(el) && !scrolled(el);
  });
  if (edge.length) {
    say('edge', lead('words touch the side of the window (' + quoted(edge.slice(0, 3)) +
      '): put them in a `container` (or give their block side padding) so they keep a margin.'));
  }

  function pinned(el) {
    for (var n = el; n && n !== document.body; n = n.parentElement) {
      var p = getComputedStyle(n).position;
      if (p === 'fixed' || p === 'sticky') return true;
    }
    return false;
  }
  function paints(el) {
    if (/^(img|video|canvas|svg|iframe)$/i.test(el.tagName)) return true;
    var s = getComputedStyle(el);
    if (Number(s.opacity) < 0.1) return false;
    return s.backgroundImage !== 'none' || !/^(transparent|rgba\(0, 0, 0, 0\))$/.test(s.backgroundColor);
  }
  var covered = [];
  var keep = window.scrollY;
  var tall = Math.min(document.documentElement.scrollHeight, 2400);
  var candidates = texts.filter(function (el) {
    return /^(H1|H2|H3|H4|P|A|BUTTON|LI|LABEL|STRONG|SPAN)$/.test(el.tagName) && !pinned(el);
  });
  for (var top = 0; top < tall && covered.length < 3; top += H) {
    window.scrollTo(0, top);
    candidates.forEach(function (el) {
      if (covered.length >= 3 || covered.indexOf(el) >= 0) return;
      var b = textBox(el);
      var x = b.left + b.width / 2;
      var y = b.top + b.height / 2;
      if (y < 0 || y >= H || x < 0 || x >= W) return;
      var at = document.elementFromPoint(x, y);
      if (!at || el.contains(at) || at.contains(el) || pinned(at)) return;
      if (paints(at)) covered.push(el);
    });
  }
  window.scrollTo(0, keep);
  if (covered.length) {
    say('covered', lead('something is drawn over the words ' + quoted(covered) +
      ': give each its own space, or keep only the photo-hero and section-photo patterns, which are made to sit over a picture.'));
  }

  function tracks(list, origin, gap) {
    var spans = [];
    var p = origin;
    list.forEach(function (t) {
      spans.push([p, p + t]);
      p += t + gap;
    });
    return spans;
  }
  function trackAt(spans, v) {
    for (var i = 0; i < spans.length; i++) {
      if (v >= spans[i][0] - 1 && v <= spans[i][1] + 1) return i;
    }
    return -1;
  }
  function sizes(value) {
    var parts = value.split(/\s+/);
    if (!parts.every(function (p) { return /px$/.test(p); })) return null;
    return parts.map(parseFloat);
  }
  var holes = [];
  all.forEach(function (g) {
    if (holes.length >= 2) return;
    var s = getComputedStyle(g);
    if (s.display !== 'grid' && s.display !== 'inline-grid') return;
    var cols = sizes(s.gridTemplateColumns);
    var rowsOf = sizes(s.gridTemplateRows);
    if (!cols || !rowsOf || cols.length < 2 || cols.length * rowsOf.length > 48 || !shown(g)) return;
    var kids = [].slice.call(g.children).filter(function (k) {
      var ks = getComputedStyle(k);
      return ks.display !== 'none' && ks.position !== 'absolute' && ks.position !== 'fixed';
    });
    if (kids.length < 2 || [].some.call(g.children, function (k) { return getComputedStyle(k).display === 'contents'; })) return;
    var gb = g.getBoundingClientRect();
    var cx = tracks(cols, gb.left + parseFloat(s.borderLeftWidth) + parseFloat(s.paddingLeft), parseFloat(s.columnGap) || 0);
    var ry = tracks(rowsOf, gb.top + parseFloat(s.borderTopWidth) + parseFloat(s.paddingTop), parseFloat(s.rowGap) || 0);
    var used = {};
    var spanning = false;
    kids.forEach(function (k) {
      var r = k.getBoundingClientRect();
      var inset = r.width > 4 && r.height > 4 ? 2 : 0;
      var c0 = trackAt(cx, r.left + inset), r0 = trackAt(ry, r.top + inset);
      if (c0 < 0 || r0 < 0) return;
      var c1 = Math.max(c0, trackAt(cx, r.right - inset)), r1 = Math.max(r0, trackAt(ry, r.bottom - inset));
      if (c1 > c0 || r1 > r0) spanning = true;
      for (var i = r0; i <= r1; i++) for (var j = c0; j <= c1; j++) used[i + ',' + j] = true;
    });
    var empty = cols.length * rowsOf.length - Object.keys(used).length;
    if (spanning && empty > 0) holes.push({ grid: g, empty: empty });
  });
  holes.forEach(function (h) {
    var named = h.grid.parentElement && h.grid.parentElement.closest('[class]');
    var name = h.grid.classList.length ? '`' + h.grid.classList[0] + '`' : named ? 'a grid in `' + named.classList[0] + '`' : 'a grid';
    say('grid_holes', lead(name + ' leaves ' + h.empty + ' empty ' + (h.empty === 1 ? 'cell' : 'cells') +
      ' beside its larger tiles: give it as many tiles as it has cells, or fewer columns.'));
  });

  var flat = [].slice.call(document.querySelectorAll('[data-img]')).filter(function (el) {
    if (el.closest('.logo, nav, header') || el.classList.contains('logo')) return false;
    if (el.checkVisibility && !el.checkVisibility({ visibilityProperty: true })) return false;
    var r = el.getBoundingClientRect();
    return r.width < 24 || r.height < 24;
  });
  if (flat.length) {
    say('flat_picture', lead('picture slots are drawn almost flat (' + quoted(flat.slice(0, 3)) +
      '): give each a ratio class or a height, and no `height:100%` inside a box with no height of its own.'));
  }
  var placed = function (el) {
    for (var n = el; n && n !== document.body; n = n.parentElement) {
      var ps = getComputedStyle(n);
      if (ps.position === 'absolute' || ps.position === 'fixed' || ps.transform !== 'none') return true;
    }
    return false;
  };
  var slots = [].slice.call(document.querySelectorAll('[data-img]')).filter(function (el) {
    return shown(el) && !placed(el) && !el.closest('.logo, nav, header');
  });
  var overlaps = [];
  for (var i = 0; i < slots.length && overlaps.length < 1; i++) {
    for (var j = i + 1; j < slots.length; j++) {
      var a = slots[i], b = slots[j];
      if (a.contains(b) || b.contains(a)) continue;
      var ra = a.getBoundingClientRect(), rb = b.getBoundingClientRect();
      var ox = Math.min(ra.right, rb.right) - Math.max(ra.left, rb.left);
      var oy = Math.min(ra.bottom, rb.bottom) - Math.max(ra.top, rb.top);
      if (ox > 8 && oy > 8 && ox * oy > 0.15 * Math.min(ra.width * ra.height, rb.width * rb.height)) {
        overlaps.push([a, b]);
        break;
      }
    }
  }
  overlaps.forEach(function (p) {
    say('overlap', lead('picture slots are drawn over each other (' + quoted(p) +
      '): a picture taller than its grid row spills into the next; let the rows size to the pictures, or give the picture its row’s height.'));
  });
  // A bar's height in % (or a fill's width) comes to nothing when what
  // holds it has no height of its own, or no rule makes it a box: it never
  // shows.
  var sizeless = [].slice.call(document.querySelectorAll('[style*="height"],[style*="width"],[style*="--v"]')).filter(function (el) {
    var st = el.getAttribute('style') || '';
    var tall = /(?:^|;)\s*height\s*:\s*([\d.]+)%/.exec(st), wide = /(?:^|;)\s*width\s*:\s*([\d.]+)%/.exec(st);
    var value = /(?:^|;)\s*--v\s*:\s*([\d.]+)%/.exec(st);
    if (el.closest('svg') || ownText(el) || !el.parentElement || !shown(el.parentElement)) return false;
    if (getComputedStyle(el).display === 'none') return false;
    var r = el.getBoundingClientRect();
    return (tall && Number(tall[1]) > 0 && r.height < 1) || (wide && Number(wide[1]) > 0 && r.width < 1) ||
      (value && Number(value[1]) > 0 && !el.children.length && (r.width < 1 || r.height < 1));
  });
  if (sizeless.length) {
    var holder = sizeless[0].parentElement.closest('.card, section, [data-screen]') || sizeless[0].parentElement;
    say('no_size', lead(sizeless.length + ' shapes in “' + label(holder) + '” are drawn with no size: their style sets a size in %, but no rule turns it into one (or what holds them has no height to take a part of), so they do not show. Draw a bar chart with `bars`.'));
  }
  // A page's own rule that reads a token nothing defines (var(--space-4)
  // without a fallback) gets no value: its padding or colour silently drops.
  var own = [].slice.call(document.querySelectorAll('style:not([data-mockupkit])')).map(function (st) { return st.textContent; })
    .concat([].slice.call(document.querySelectorAll('[style]')).map(function (el) { return el.getAttribute('style'); })).join('\n');
  var everything = own + [].slice.call(document.querySelectorAll('style[data-mockupkit]')).map(function (st) { return st.textContent; }).join('\n');
  var defined = {};
  everything.replace(/(--[\w-]+)\s*:/g, function (m, name) { defined[name] = true; });
  var unknown = {};
  own.replace(/var\(\s*(--[\w-]+)\s*\)/g, function (m, name) { if (!defined[name]) unknown[name] = true; });
  var names = Object.keys(unknown);
  if (names.length) {
    say('unknown_token', 'The page’s own styles read ' + names.slice(0, 6).map(function (n) { return '`' + n + '`'; }).join(', ') +
      ', which nothing defines, so those paddings, gaps or colours come out empty. Use the kit’s own values (`--radius`, `--card-pad`, `--grid-gap`, `--primary`, `--muted`, `--border`) or plain lengths.');
  }
  // Each tab shows the panel with its id: a tab with no panel leaves its
  // content showing under every tab.
  var orphan = [];
  [].forEach.call(document.querySelectorAll('[data-tabs] [data-tab]'), function (t) {
    var id = t.getAttribute('data-tab');
    if (!document.querySelector('[data-panel="' + id.replace(/"/g, '') + '"]') && orphan.indexOf(id) < 0) orphan.push(id);
  });
  if (orphan.length) {
    say('tab_without_panel', 'The tabs ' + orphan.slice(0, 4).map(function (id) { return '“' + id + '”'; }).join(', ') +
      ' have no panel: give the content each tab shows `data-panel` with the tab’s id, so only the chosen tab’s panel shows.');
  }
  return JSON.stringify(out);
})
