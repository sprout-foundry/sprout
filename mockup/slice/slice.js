// Slice a rendered page into components: the landmarks and top-level
// blocks it is made of (header, nav, each top-level section of main or of
// the body, footer), and a block holding repeated children split into the
// container and its item. Every component holds the CSS rules that apply
// to it, and the values that differ between its uses are its inputs. No
// model anywhere: structure and the browser decide everything.
//
// opts: { selector: string } — selector limits the slice to one element;
// empty slices document.body.
//
// Returns a JSON string: { title, baseCss, components: [{name, html, css,
// inputs: [{key, kind}]}], uses: [{component, values, items}] } or { error }.
//
// Placeholder convention (see slice.go): a component's html holds the FIRST
// use's values, with every value that differs between its uses marked so
// Recompose can find it again:
//   - a differing own text or button label: data-c="cN" on the element
//     (kind "text" or "label");
//   - a differing image src: data-cs="cN" on the <img>;
//   - a differing link href: data-ch="cN" on the <a>;
//   - a repeated group: a hole (the comment <!-- items:<itemName> -->) where
//     the repeated children sat.
(() => {
  const opts = __OPTS__;
  const selector = String((opts && opts.selector) || '').trim();
  if (selector && !document.querySelector(selector)) {
    return JSON.stringify({ error: 'selector not found: ' + selector });
  }
  const root = selector ? document.querySelector(selector) : document.body;
  if (!root) {
    return JSON.stringify({ error: 'no body' });
  }

  // -- rules flattened with their media context -------------------------------
  const rawRules = [];
  for (const sheet of Array.from(document.styleSheets)) {
    let cssRules;
    try {
      cssRules = Array.from(sheet.cssRules || []);
    } catch (_e) {
      continue; // a CORS-blocked stylesheet: nothing to slice
    }
    for (const rule of cssRules) {
      if (rule.type === 4) { // MEDIA_RULE
        const media = String(rule.conditionText || '').trim();
        if (window.matchMedia(media).matches) {
          for (const inner of Array.from(rule.cssRules || [])) {
            if (inner.type === 1) {
              rawRules.push({ media, text: inner.cssText, type: 'rule' });
            } else {
              rawRules.push({ media, text: inner.cssText, type: 'at' });
            }
          }
        } else {
          rawRules.push({ media: '', text: rule.cssText, type: 'at' });
        }
      } else if (rule.type === 1) {
        rawRules.push({ media: '', text: rule.cssText, type: 'rule' });
      } else {
        rawRules.push({ media: '', text: rule.cssText, type: 'at' });
      }
    }
  }

  // -- blocks ------------------------------------------------------------------
  const isLandmark = (t) => t === 'HEADER' || t === 'NAV' || t === 'FOOTER';
  const blocks = [];
  for (const child of Array.from(root.children)) {
    if (child.tagName === 'MAIN') {
      for (const s of Array.from(child.children)) {
        blocks.push({ element: s, kind: 'section' });
      }
      continue;
    }
    blocks.push({ element: child, kind: isLandmark(child.tagName) ? 'landmark' : 'section' });
  }
  if (!blocks.length) {
    blocks.push({ element: root, kind: 'section' });
  }

  // -- repeated groups: siblings of the same shape -------------------------------
  // Same tag and class skeleton at every level, ignoring text, image sources
  // and link targets — the shape itself never reads text or attributes.
  function shapeOf(el) {
    return {
      tag: el.tagName,
      cls: String(el.getAttribute('class') || '').trim().split(/\s+/).join(' '),
      children: Array.from(el.children).map(shapeOf),
    };
  }
  function signature(el) { return JSON.stringify(shapeOf(el)); }
  const groupsByBlock = blocks.map((block) => {
    const children = Array.from(block.element.children);
    const used = new Set();
    const groups = [];
    for (let i = 0; i < children.length; i++) {
      if (used.has(i)) continue;
      const sig = signature(children[i]);
      const idx = [i];
      for (let j = i + 1; j < children.length; j++) {
        if (used.has(j)) continue;
        if (signature(children[j]) === sig) {
          idx.push(j);
          used.add(j);
        }
      }
      used.add(i);
      if (idx.length >= 2) groups.push(idx);
    }
    return groups;
  });

  // -- names ---------------------------------------------------------------------
  const usedNames = new Set();
  function unique(name) {
    let n = name;
    let i = 2;
    while (usedNames.has(n)) n = name + '-' + i++;
    usedNames.add(n);
    return n;
  }
  function slug(s) {
    return String(s || '').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '');
  }
  function itemName(containerName) {
    const base = containerName.endsWith('s') ? containerName.slice(0, -1) : containerName + '-item';
    return unique(base);
  }
  function headingSlug(block) {
    const h = block.element.querySelector('h1,h2,h3,h4,h5,h6');
    return h ? slug(h.textContent.trim()) : '';
  }
  function blockName(block, index) {
    if (block.kind === 'landmark') return unique(block.element.tagName.toLowerCase());
    const h = headingSlug(block);
    if (h) return unique(h);
    return unique('section-' + (index + 1));
  }

  // -- serialization helpers ------------------------------------------------------
  function stripClone(clone) {
    for (const el of [clone, ...Array.from(clone.querySelectorAll('*'))]) {
      for (const attr of Array.from(el.attributes)) {
        const name = attr.name.toLowerCase();
        if (name.startsWith('on')) el.removeAttribute(attr.name);
        if (urlAttribute(name) && isScriptURL(attr.value)) el.removeAttribute(attr.name);
      }
      for (const child of Array.from(el.children)) {
        const tag = child.tagName;
        if (tag === 'SCRIPT' || tag === 'STYLE' || tag === 'IFRAME' || tag === 'OBJECT' ||
            tag === 'EMBED' || tag === 'BASE' || tag === 'LINK' || tag === 'META' ||
            tag === 'NOSCRIPT' || tag === 'PORTAL') {
          el.removeChild(child);
        }
      }
    }
    return clone;
  }
  function urlAttribute(name) {
    return name === 'href' || name === 'src' || name === 'action' || name === 'formaction' ||
      name === 'xlink:href' || name === 'poster' || name === 'background' || name === 'data' ||
      name === 'srcdoc';
  }
  function isScriptURL(v) {
    const nv = String(v || '').toLowerCase().replace(/[\s\x01-\x1f]/g, '');
    return nv.startsWith('javascript:') || nv.startsWith('vbscript:') || nv.startsWith('data:text/html');
  }

  function serializeElement(el) {
    const clone = stripClone(el.cloneNode(true));
    return clone.outerHTML;
  }

  // -- differing inputs ------------------------------------------------------------
  function eachElement(el, fn) {
    fn(el);
    for (const child of Array.from(el.children)) eachElement(child, fn);
  }

  function ownText(el) {
    let text = '';
    for (const node of Array.from(el.childNodes)) {
      if (node.nodeType === 3) text += node.textContent;
    }
    return String(text).trim().replace(/\s+/g, ' ');
  }

  function inputLabel(el) {
    const type = String(el.getAttribute('type') || '').toLowerCase();
    return el.tagName === 'BUTTON' || (el.tagName === 'INPUT' && /^(submit|button|reset|image)$/.test(type));
  }

  function pathOf(el, rootEl) {
    const path = [];
    let node = el;
    while (node && node !== rootEl) {
      const parent = node.parentNode;
      if (!parent) break;
      path.unshift(String(Array.from(parent.children).indexOf(node)));
      node = parent;
    }
    return path;
  }

  function elAtPath(rootEl, path) {
    let node = rootEl;
    for (const i of path) {
      if (!node) return null;
      node = Array.from(node.children)[Number(i)];
    }
    return node;
  }

  // inputsForGroup collects every value that differs between the items of
  // a group. Returns [{key, kind, path, firstValue}] in document order.
  function inputsForGroup(idx, children) {
    const items = idx.map((i) => children[i]);
    const first = items[0];
    const defs = [];
    let next = 1;
    eachElement(first, (el) => {
      const own = ownText(el);
      if (own) {
        let differ = false;
        for (let j = 1; j < items.length; j++) {
          const sibling = elAtPath(items[j], pathOf(el, first));
          if (ownText(sibling) !== own) { differ = true; break; }
        }
        if (differ) {
          defs.push({ key: 'c' + next++, kind: inputLabel(el) ? 'label' : 'text', path: pathOf(el, first), firstValue: own });
          return;
        }
      }
      if (el.tagName === 'INPUT' && (/^(submit|button|reset|image)$/.test(String(el.getAttribute('type') || '').toLowerCase()))) {
        const value = el.getAttribute('value') || '';
        let differ = false;
        for (let j = 1; j < items.length; j++) {
          const sibling = elAtPath(items[j], pathOf(el, first));
          if ((sibling.getAttribute('value') || '') !== value) { differ = true; break; }
        }
        if (differ) {
          defs.push({ key: 'c' + next++, kind: 'label', path: pathOf(el, first), firstValue: value });
        }
        return;
      }
      if (el.tagName === 'IMG') {
        const src = el.getAttribute('src') || '';
        let differ = false;
        for (let j = 1; j < items.length; j++) {
          const sibling = elAtPath(items[j], pathOf(el, first));
          if ((sibling.getAttribute('src') || '') !== src) { differ = true; break; }
        }
        if (differ) defs.push({ key: 'c' + next++, kind: 'src', path: pathOf(el, first), firstValue: src });
        return;
      }
      if (el.tagName === 'A') {
        const href = el.getAttribute('href') || '';
        let differ = false;
        for (let j = 1; j < items.length; j++) {
          const sibling = elAtPath(items[j], pathOf(el, first));
          if ((sibling.getAttribute('href') || '') !== href) { differ = true; break; }
        }
        if (differ) defs.push({ key: 'c' + next++, kind: 'href', path: pathOf(el, first), firstValue: href });
        return;
      }
    });
    return defs;
  }

  function valuesForItem(defs, item) {
    const values = {};
    for (const def of defs) {
      const el = elAtPath(item, def.path);
      if (!el) continue;
      if (def.kind === 'src') values[def.key] = el.getAttribute('src') || '';
      else if (def.kind === 'href') values[def.key] = el.getAttribute('href') || '';
      else if (def.kind === 'label' && el.tagName === 'INPUT') values[def.key] = el.getAttribute('value') || '';
      else values[def.key] = ownText(el);
    }
    return values;
  }

  function serializeItem(first, defs) {
    const clone = stripClone(first.cloneNode(true));
    for (const def of defs) {
      const el = elAtPath(clone, def.path);
      if (!el) continue;
      if (def.kind === 'src') {
        el.setAttribute('data-cs', def.key);
      } else if (def.kind === 'href') {
        el.setAttribute('data-ch', def.key);
      } else if (def.kind === 'label' && el.tagName === 'INPUT') {
        el.setAttribute('data-c', def.key);
      } else {
        el.setAttribute('data-c', def.key);
      }
    }
    return clone.outerHTML;
  }

  function serializeContainer(blockElement, groups, itemDefs, liveChildren) {
    const clone = stripClone(blockElement.cloneNode(false));
    for (const child of Array.from(clone.children)) clone.removeChild(child);
    const groupedSet = new Set();
    for (const idx of groups) for (const i of idx) groupedSet.add(i);
    for (let i = 0; i < liveChildren.length; i++) {
      const child = liveChildren[i];
      if (groupedSet.has(i)) {
        const def = itemDefs.find((d) => d.idx[0] === i);
        if (def) {
          clone.appendChild(document.createComment(' items:' + def.name + ' '));
        }
        continue;
      }
      clone.appendChild(stripClone(child.cloneNode(true)));
    }
    return clone.outerHTML;
  }

  // -- component build -------------------------------------------------------------
  const components = [];
  const componentElements = [];
  const uses = [];
  blocks.forEach((block, blockIndex) => {
    const groups = groupsByBlock[blockIndex];
    const containerName = blockName(block, blockIndex);

    if (!groups.length) {
      const html = serializeElement(block.element);
      components.push({ name: containerName, html, css: '', inputs: [] });
      componentElements.push([block.element, ...Array.from(block.element.querySelectorAll('*'))]);
      uses.push({ component: containerName, values: {}, items: [] });
      return;
    }

    const liveChildren = Array.from(block.element.children);
    const groupedSet = new Set();
    for (const idx of groups) for (const i of idx) groupedSet.add(i);

    // Item components.
    const itemDefs = [];
    for (const idx of groups) {
      const itemNameStr = itemName(containerName);
      const first = liveChildren[idx[0]];
      const defs = inputsForGroup(idx, liveChildren);
      const html = serializeItem(first, defs);
      components.push({
        name: itemNameStr,
        html,
        css: '',
        inputs: defs.map((d) => ({ key: d.key, kind: d.kind })),
      });
      componentElements.push([first, ...Array.from(first.querySelectorAll('*'))]);
      itemDefs.push({ name: itemNameStr, idx, defs });
    }

    // Container.
    const containerHtml = serializeContainer(block.element, groups, itemDefs, liveChildren);
    components.push({ name: containerName, html: containerHtml, css: '', inputs: [] });
    const containerElements = [];
    eachElement(block.element, (el) => {
      if (groupedSet.has(liveChildren.indexOf(el))) return;
      containerElements.push(el);
    });
    componentElements.push(containerElements);

    // Use.
    const items = [];
    for (const def of itemDefs) {
      for (const i of def.idx) {
        items.push({ component: def.name, values: valuesForItem(def.defs, liveChildren[i]) });
      }
    }
    uses.push({ component: containerName, values: {}, items });
  });

  // -- CSS classification -------------------------------------------------------------
  const baseCss = [];
  const componentRules = components.map(() => []);
  const componentSeen = components.map(() => new Set());

  for (const rec of rawRules) {
    const base = rec.type === 'at' || baseDeclaration(rec.text);
    if (base) { baseCss.push(rec.text); continue; }
    const selector = baseSelector(rec.text);
    if (!selector) { baseCss.push(rec.text); continue; }
    // One component matches a rule when any of its elements matches any
    // base selector of the rule (the rule's pseudo-elements and trailing
    // hover/focus pseudo-classes already dropped).
    const matched = [];
    for (let i = 0; i < components.length; i++) {
      const els = componentElements[i];
      let found = false;
      for (const sel of selector.split(',')) {
        for (const el of els) {
          try {
            if (el.matches(sel)) { found = true; break; }
          } catch (_e) { /* invalid selector */ }
        }
        if (found) break;
      }
      if (found) matched.push(i);
    }
    if (matched.length === 0 || matched.length === components.length) {
      // Matches nothing measurable, or every component: once to the base.
      baseCss.push(rec.text);
      continue;
    }
    for (const i of matched) {
      if (!componentSeen[i].has(rec.text)) {
        componentSeen[i].add(rec.text);
        componentRules[i].push(rec.text);
      }
    }
  }

  for (let i = 0; i < components.length; i++) {
    components[i].css = componentRules[i].join('\n');
  }

  // Base css is deduplicated by normalized text.
  const baseOut = [];
  const seenBase = new Set();
  for (const text of baseCss) {
    const key = text.trim().replace(/\s+/g, ' ');
    if (!seenBase.has(key)) { seenBase.add(key); baseOut.push(text); }
  }

  return JSON.stringify({
    title: document.title || '',
    baseCss: baseOut.join('\n'),
    components,
    uses,
  });

  // ---- helpers ----

  function baseDeclaration(text) {
    const trimmed = String(text || '').trim();
    if (/^@/.test(trimmed)) return true; // any @-rule: @font-face, @keyframes, @property, @layer, @import
    const open = trimmed.indexOf('{');
    const close = trimmed.lastIndexOf('}');
    if (open < 0 || close < 0 || close <= open) return true;
    const selectorText = trimmed.slice(0, open).trim();
    const selectorParts = selectorText.split(',').map((s) => s.trim().toLowerCase().split(/\s+/));
    for (const parts of selectorParts) {
      if (parts.some((p) => p !== 'html' && p !== 'body' && p !== ':root')) return false;
    }
    // All declarations are custom properties: base.
    const body = trimmed.slice(open + 1, close);
    const decls = body.split(';').map((s) => s.trim()).filter((s) => s !== '');
    if (decls.length && decls.every((d) => d.split(':')[0].trim().startsWith('--'))) return true;
    // html/body/:root selector: base — but a custom-property-only rule on a
    // component selector would already have returned true; the selector-only
    // html/body/:root rule is base.
    return true;
  }

  function baseSelector(text) {
    const trimmed = String(text || '').trim();
    const open = trimmed.indexOf('{');
    if (open < 0) return '';
    const selector = trimmed.slice(0, open).trim();
    const parts = selector.split(',').map((part) => {
      let p = part.trim();
      p = p.replace(/::?(before|after)\s*$/i, '').trim();
      p = p.replace(/(:hover|:focus|:focus-visible|:focus-within|:active|:first-child|:last-child|:nth-child\([^)]*\)|:nth-of-type\([^)]*\)|:only-child)\s*$/i, '').trim();
      return p;
    });
    const cleaned = parts.filter((p) => p !== '');
    if (!cleaned.length) return '';
    return cleaned.join(',');
  }
})()
