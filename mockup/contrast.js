(function () {
  // Texts on the shown screen whose contrast with what is behind them is
  // below WCAG AA. A text over a picture or a gradient is skipped: its
  // background cannot be read as one colour.
  function parse(c) {
    var m = c.match(/rgba?\(([^)]+)\)/);
    if (m) {
      var p = m[1].split(/[\s,\/]+/).filter(Boolean).map(Number);
      return [p[0], p[1], p[2], p.length > 3 ? p[3] : 1];
    }
    m = c.match(/color\(srgb\s+([^)]+)\)/);
    if (m) {
      var q = m[1].split(/[\s\/]+/).filter(Boolean).map(Number);
      return [q[0] * 255, q[1] * 255, q[2] * 255, q.length > 3 ? q[3] : 1];
    }
    return null;
  }
  function over(top, bottom) {
    var a = top[3];
    return [top[0] * a + bottom[0] * (1 - a), top[1] * a + bottom[1] * (1 - a), top[2] * a + bottom[2] * (1 - a), 1];
  }
  function lum(c) {
    var ch = [c[0], c[1], c[2]].map(function (v) {
      v /= 255;
      return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
    });
    return 0.2126 * ch[0] + 0.7152 * ch[1] + 0.0722 * ch[2];
  }
  // The colour behind el: the backgrounds up the tree that lie under its
  // middle, blended, or null when a picture or gradient is in the way.
  function behind(el) {
    var layers = [];
    var r = el.getBoundingClientRect();
    var x = r.left + r.width / 2, y = r.top + r.height / 2;
    for (var n = el; n && n.nodeType === 1; n = n.parentElement) {
      if (n !== document.body && n !== document.documentElement) {
        var b = n.getBoundingClientRect();
        if (x < b.left || x > b.right || y < b.top || y > b.bottom) continue;
      }
      var cs = getComputedStyle(n);
      if (cs.backgroundImage && cs.backgroundImage !== 'none') return null;
      if (n.tagName === 'IMG' || n.tagName === 'VIDEO') return null;
      var bg = parse(cs.backgroundColor);
      if (bg && bg[3] > 0) {
        layers.push(bg);
        if (bg[3] >= 1) break;
      }
    }
    var c = [255, 255, 255, 1];
    for (var i = layers.length - 1; i >= 0; i--) c = over(layers[i], c);
    return c;
  }
  function where(el) {
    var path = [];
    for (var n = el; n && n !== document.body && path.length < 3; n = n.parentElement) {
      path.push(n.tagName.toLowerCase() + (n.classList.length ? '.' + [].slice.call(n.classList).join('.') : ''));
    }
    return path.join(' < ');
  }
  var seen = {};
  var out = [];
  var walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (var t = walker.nextNode(); t; t = walker.nextNode()) {
    var text = t.nodeValue.replace(/\s+/g, ' ').trim();
    if (text.length < 2 || seen[text]) continue;
    var el = t.parentElement;
    if (!el || el.closest('[hidden], script, style, svg, [aria-hidden="true"]')) continue;
    var r = el.getBoundingClientRect();
    if (!r.width || !r.height) continue;
    var cs = getComputedStyle(el);
    if (cs.visibility === 'hidden' || Number(cs.opacity) < 0.1) continue;
    var fg = parse(cs.color);
    var bg = behind(el);
    if (!fg || !bg) continue;
    fg = over(fg, bg);
    var l1 = lum(fg), l2 = lum(bg);
    var ratio = (Math.max(l1, l2) + 0.05) / (Math.min(l1, l2) + 0.05);
    var size = parseFloat(cs.fontSize);
    var bold = Number(cs.fontWeight) >= 700;
    var need = size >= 24 || (size >= 18.66 && bold) ? 3 : 4.5;
    if (ratio < need) {
      seen[text] = true;
      out.push({ text: text.slice(0, 80), ratio: Math.round(ratio * 10) / 10, need: need, where: where(el) });
    }
  }
  out.sort(function (a, b) { return a.ratio - b.ratio; });
  return JSON.stringify(out.slice(0, 12));
})()
