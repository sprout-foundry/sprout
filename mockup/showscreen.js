(function (id) {
  // Shows one screen the way the kit's runtime does, even when the page's own
  // CSS hides its screens, and returns the id of the screen shown.
  var screens = [].slice.call(document.querySelectorAll('[data-screen]'));
  if (!screens.length) return '';
  document.body.classList.add('screens-ready');
  var found = screens.filter(function (s) { return s.getAttribute('data-screen') === id; })[0] || screens[0];
  screens.forEach(function (s) {
    if (s.getAttribute('data-kit-shown')) {
      s.style.removeProperty('display');
      s.removeAttribute('data-kit-shown');
    }
    var on = s === found;
    s.classList.toggle('is-shown', on);
    s.hidden = !on;
    if (on && getComputedStyle(s).display === 'none') {
      s.style.display = 'block';
      s.setAttribute('data-kit-shown', '1');
    }
  });
  var shown = found.getAttribute('data-screen') || '';
  [].forEach.call(document.querySelectorAll('[data-go]'), function (a) {
    a.classList.toggle('active', a.getAttribute('data-go') === shown);
  });
  window.scrollTo(0, 0);
  return shown;
})
