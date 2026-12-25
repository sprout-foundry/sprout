(function () {
  // Fills every empty picture slot with a stand-in photo, the way the
  // design's pictures fill them, and reports the words a filled slot hides.
  // Returns null when there is no slot to fill.
  function shown(el) {
    var s = getComputedStyle(el);
    if (s.display === 'none' || s.visibility === 'hidden' || Number(s.opacity) === 0) return false;
    var r = el.getBoundingClientRect();
    return r.width > 0 && r.height > 0;
  }
  function ownText(el) {
    for (var n = el.firstChild; n; n = n.nextSibling) {
      if (n.nodeType === 3 && n.nodeValue.trim().length > 1) return true;
    }
    return false;
  }
  // Words meant to be read: a heading, a button or link, or a sentence. A
  // short label such as “Studio photo” is the slot's placeholder, hidden on
  // purpose.
  function meant(el) {
    if (/^(H[1-6]|A|BUTTON)$/.test(el.tagName) || el.closest('.btn')) return true;
    return (el.innerText || '').trim().split(/\s+/).length >= 4;
  }
  var slots = [].slice.call(document.querySelectorAll('[data-img]')).filter(function (el) {
    return el.tagName !== 'IMG' && !el.classList.contains('has-img');
  });
  if (!slots.length) return JSON.stringify(null);
  var words = [];
  slots.forEach(function (slot) {
    [].forEach.call(slot.querySelectorAll('*'), function (el) {
      if (ownText(el) && shown(el) && meant(el)) words.push({ el: el, slot: slot, text: (el.innerText || '').replace(/\s+/g, ' ').trim() });
    });
  });
  var photo = 'data:image/svg+xml,' + encodeURIComponent(
    '<svg xmlns="http://www.w3.org/2000/svg" width="1600" height="1000"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1">' +
    '<stop offset="0" stop-color="#9a9580"/><stop offset=".55" stop-color="#5d6b70"/><stop offset="1" stop-color="#34393a"/>' +
    '</linearGradient></defs><rect width="1600" height="1000" fill="url(#g)"/></svg>');
  slots.forEach(function (el) {
    el.style.setProperty('--img', 'url("' + photo + '")');
    el.style.setProperty('background', 'url("' + photo + '") center/cover no-repeat', 'important');
    el.classList.add('has-img');
  });
  var lost = words.filter(function (w) {
    return !shown(w.el);
  });
  var out = [];
  var seen = {};
  lost.forEach(function (w) {
    if (seen[w.slot.getAttribute('data-img')] || out.length >= 3) return;
    seen[w.slot.getAttribute('data-img')] = true;
    var t = w.text;
    out.push({
      kind: 'hidden_by_picture',
      text: 'Once its picture is in, the picture slot “' + (w.slot.getAttribute('data-label') || w.slot.getAttribute('data-img')) +
        '” hides the words inside it (“' + (t.length > 40 ? t.slice(0, 40) + '…' : t) +
        '”): a filled slot shows only its picture, a `float-card`, a `media-caption` or a `photo-hero-text`, so put other words beside the slot.',
    });
  });
  return JSON.stringify(out);
})()
