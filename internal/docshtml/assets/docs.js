// docs.js — behavior for generated PatentMine docs-html pages (adapted from FlipVideo).
// Runs deferred, before the mermaid CDN module:
//  1. Converts mermaid fences (<pre><code class="language-mermaid">) to <pre class="mermaid">.
//  2. Wires sidebar page search (all-files index via search-index.js, or this file only).
//  3. Wires per-table row filtering and click-to-sort column headers.
//  4. Scrolls sidebar to active doc link and renders build stamp from build-stamp.js.
(() => {
  'use strict';

  const pendingQueryKey = 'patentmine-docs-search';
  const pendingTitlesKey = 'patentmine-docs-search-titles';
  const titleSelector = 'h1, h2, h3, h4, h5, h6, thead th';
  const maxResultsShown = 50;
  const maxHitsPerFile = 5;
  const searchDebounceMs = 150;
  const snippetContext = 60;

  const unwrapMarks = (root, cls) => {
    for (const mark of root.querySelectorAll(`mark.${cls}`)) {
      const parent = mark.parentNode;
      while (mark.firstChild) parent.insertBefore(mark.firstChild, mark);
      parent.removeChild(mark);
      parent.normalize();
    }
  };

  const escapeRegExp = (s) => RegExp.escape?.(s) ?? s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

  const textNodes = (root) => {
    const out = [];
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, {
      acceptNode(node) {
        if (!node.nodeValue?.trim()) return NodeFilter.FILTER_REJECT;
        const el = node.parentElement;
        if (!el) return NodeFilter.FILTER_REJECT;
        if (el.closest('pre.mermaid, .table-filter, .page-search, script, style')) {
          return NodeFilter.FILTER_REJECT;
        }
        return NodeFilter.FILTER_ACCEPT;
      },
    });
    let node;
    while ((node = walker.nextNode())) out.push(node);
    return out;
  };

  const highlightInNodes = (nodes, re, cls) => {
    let count = 0;
    for (const node of nodes) {
      const text = node.nodeValue;
      re.lastIndex = 0;
      let frag = null;
      let last = 0;
      let match;
      while ((match = re.exec(text)) !== null) {
        if (match[0] === '') {
          re.lastIndex += 1;
          if (re.lastIndex > text.length) break;
          continue;
        }
        frag ??= document.createDocumentFragment();
        frag.appendChild(document.createTextNode(text.slice(last, match.index)));
        const mark = document.createElement('mark');
        mark.className = cls;
        mark.textContent = match[0];
        frag.appendChild(mark);
        count += 1;
        last = match.index + match[0].length;
        if (!re.global) break;
      }
      if (frag) {
        frag.appendChild(document.createTextNode(text.slice(last)));
        node.parentNode.replaceChild(frag, node);
      }
    }
    return count;
  };

  // 1. Mermaid fence conversion
  const convertMermaidFences = () => {
    for (const code of document.querySelectorAll('pre code.language-mermaid')) {
      const old = code.closest('pre');
      if (!old) continue;
      const pre = document.createElement('pre');
      pre.className = 'mermaid';
      pre.textContent = code.textContent;
      old.replaceWith(pre);
    }
  };

  // 2. Page search
  const readSearchIndex = () => (Array.isArray(window.docsSearchIndex) ? window.docsSearchIndex : null);

  const firstMatchIndex = (text, re) => {
    re.lastIndex = 0;
    const match = re.exec(text);
    if (!match || match[0] === '') return -1;
    return match.index;
  };

  const snippet = (text, at, len) => {
    const start = Math.max(0, at - snippetContext);
    const end = Math.min(text.length, at + len + snippetContext);
    const prefix = start > 0 ? '… ' : '';
    const suffix = end < text.length ? ' …' : '';
    return `${prefix}${text.slice(start, end).replace(/\s+/g, ' ')}${suffix}`;
  };

  const wireGlobalSearch = () => {
    const input = document.getElementById('page-search');
    if (!input) return;
    const regexBox = document.getElementById('page-search-regex');
    const thisFileBox = document.getElementById('page-search-this-file');
    const titlesBox = document.getElementById('page-search-titles');
    const status = document.querySelector('.page-search-status');
    const results = document.querySelector('.page-search-results');
    const article = document.querySelector('main article');
    if (!article) return;
    const index = readSearchIndex();
    let hits = [];
    let allHits = [];
    let current = -1;
    let timer = 0;

    const setStatus = (text) => {
      if (status) status.textContent = text;
    };
    const thisFileOnly = () => Boolean(thisFileBox?.checked);
    const titlesOnly = () => Boolean(titlesBox?.checked);

    const searchedNodes = () =>
      titlesOnly() ? [...article.querySelectorAll(titleSelector)].flatMap(textNodes) : textNodes(article);

    const searchedText = (section) =>
      titlesOnly()
        ? [section.t, section.h, ...(section.tb ?? []).map((tb) => tb.c)].filter(Boolean).join('\n')
        : `${section.h ? section.h + '\n' : ''}${section.x ?? ''}`;

    const clear = () => {
      unwrapMarks(article, 'global-hit');
      hits = [];
      allHits = [];
      current = -1;
      if (results) results.textContent = '';
      setStatus('');
    };

    const matchedTable = (section, re) =>
      titlesOnly() ? (section.tb ?? []).find((tb) => firstMatchIndex(tb.c, re) >= 0) : undefined;

    const buildMatcher = (q) => new RegExp(regexBox?.checked ? q : escapeRegExp(q), 'gi');

    const apply = () => {
      clear();
      const q = input.value;
      if (!q) return;
      if (thisFileOnly() || !index) applyThisFile(q);
      else applyAllFiles(q);
    };

    const applyThisFile = (q) => {
      let re;
      try {
        re = buildMatcher(q);
      } catch {
        setStatus('invalid regex');
        return;
      }
      const n = highlightInNodes(searchedNodes(), re, 'global-hit');
      hits = [...article.querySelectorAll('mark.global-hit')];
      if (n === 0) {
        setStatus('no matches in this file');
        return;
      }
      setStatus(`${n} match${n === 1 ? '' : 'es'} in this file — Enter jumps`);
    };

    const applyAllFiles = (q) => {
      let re;
      try {
        re = buildMatcher(q);
      } catch {
        setStatus('invalid regex');
        return;
      }
      let total = 0;
      const groups = new Map();
      for (const section of index) {
        const text = searchedText(section);
        const at = firstMatchIndex(text, re);
        if (at < 0) continue;
        total += 1;
        if (!groups.has(section.p)) {
          groups.set(section.p, { title: section.t || section.p, hits: [] });
        }
        const group = groups.get(section.p);
        if (group.hits.length < maxHitsPerFile) group.hits.push({ section, at, table: matchedTable(section, re) });
      }
      if (total === 0) {
        setStatus('no matches in any file');
        return;
      }
      setStatus(`${total} match${total === 1 ? '' : 'es'} in ${groups.size} file${groups.size === 1 ? '' : 's'} — Enter opens the first`);
      renderResults(groups, q, total);
    };

    const renderResults = (groups, q, total) => {
      if (!results) return;
      let shown = 0;
      for (const group of groups.values()) {
        if (shown >= maxResultsShown) break;
        let head = null;
        for (const hit of group.hits) {
          if (shown >= maxResultsShown) break;
          if (!head) {
            head = document.createElement('div');
            head.className = 'sr-file';
            head.textContent = group.title;
            results.appendChild(head);
          }
          shown += 1;
          const link = document.createElement('a');
          link.className = 'sr-hit';
          const anchor = hit.table?.a ?? hit.section.a;
          link.href = `${hit.section.p}${anchor ? `#${anchor}` : ''}`;
          link.dataset.query = q;
          const label = document.createElement('span');
          label.className = 'sr-heading';
          label.textContent = hit.section.h || '(top of page)';
          const snip = document.createElement('span');
          snip.className = 'sr-snippet';
          snip.textContent = titlesOnly()
            ? hit.table?.c ?? ''
            : snippet(hit.section.x ?? '', Math.max(0, hit.at - (hit.section.h ? hit.section.h.length + 1 : 0)), q.length);
          link.append(label, snip);
          results.appendChild(link);
          allHits.push(link);
        }
      }
      if (total > shown) {
        const more = document.createElement('div');
        more.className = 'sr-more';
        more.textContent = `showing ${shown} of ${total} — refine the query`;
        results.appendChild(more);
      }
    };

    const go = (link) => {
      try {
        window.sessionStorage.setItem(pendingQueryKey, link.dataset.query || input.value);
        window.sessionStorage.setItem(pendingTitlesKey, String(titlesOnly()));
      } catch {
        // storage unavailable
      }
      window.location.href = link.href;
    };

    const jump = (dir) => {
      if (!hits.length) return;
      hits[current]?.classList.remove('global-current');
      current = (current + dir + hits.length) % hits.length;
      hits[current].classList.add('global-current');
      hits[current].scrollIntoView({ block: 'center' });
      setStatus(`${current + 1} of ${hits.length}`);
    };

    results?.addEventListener('click', (ev) => {
      const link = ev.target.closest?.('a.sr-hit');
      if (!link) return;
      ev.preventDefault();
      go(link);
    });

    const schedule = () => {
      window.clearTimeout(timer);
      timer = window.setTimeout(apply, searchDebounceMs);
    };

    input.addEventListener('input', schedule);
    regexBox?.addEventListener('change', apply);
    thisFileBox?.addEventListener('change', apply);
    titlesBox?.addEventListener('change', apply);
    input.addEventListener('keydown', (ev) => {
      if (ev.key !== 'Enter') return;
      ev.preventDefault();
      if (thisFileOnly() || !index) {
        if (!hits.length) apply();
        jump(ev.shiftKey ? -1 : 1);
        return;
      }
      if (!allHits.length) apply();
      if (allHits.length) go(allHits[0]);
    });

    let pending = null;
    try {
      pending = window.sessionStorage.getItem(pendingQueryKey);
      window.sessionStorage.removeItem(pendingQueryKey);
      if (titlesBox) titlesBox.checked = window.sessionStorage.getItem(pendingTitlesKey) === 'true';
      window.sessionStorage.removeItem(pendingTitlesKey);
    } catch {
      // storage unavailable
    }
    if (pending) {
      input.value = pending;
      applyThisFile(pending);
      const target = window.location.hash ? document.getElementById(decodeURIComponent(window.location.hash.slice(1))) : null;
      const from = target
        ? hits.findIndex((h) => target.contains(h) || target.compareDocumentPosition(h) & Node.DOCUMENT_POSITION_FOLLOWING)
        : -1;
      current = from > 0 ? from - 1 : -1;
      jump(1);
      input.scrollIntoView?.({ block: 'nearest' });
    }
  };

  // 3. Tables: row filter + click-to-sort headers
  const wireTables = () => {
    for (const table of document.querySelectorAll('main article table')) {
      const tbody = table.tBodies[0];
      if (!tbody) continue;
      const originalRows = [...tbody.rows];

      // Row filter
      const box = table.previousElementSibling;
      if (box?.classList.contains('table-filter')) {
        const input = box.querySelector('input[type="search"]');
        const count = document.createElement('span');
        count.className = 'table-count';
        box.appendChild(count);
        const update = () => {
          const words = (input?.value ?? '').trim().toLowerCase().split(/\s+/).filter(Boolean);
          let shown = 0;
          for (const row of tbody.rows) {
            const text = row.textContent.toLowerCase();
            const ok = words.every((w) => text.includes(w));
            row.dataset.filtered = ok ? 'false' : 'true';
            if (ok) shown += 1;
          }
          count.textContent = words.length ? `${shown} of ${tbody.rows.length} rows` : `${tbody.rows.length} rows`;
        };
        input?.addEventListener('input', update);
        update();
      }

      // Column sort
      const headRow = table.tHead?.rows[0];
      if (!headRow) continue;
      let sortCol = -1;
      let sortDir = 0; // 0 original, 1 asc, -1 desc
      const arrows = [];
      [...headRow.cells].forEach((th, idx) => {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'sort';
        while (th.firstChild) btn.appendChild(th.firstChild);
        const arrow = document.createElement('span');
        arrow.className = 'arrow';
        btn.appendChild(arrow);
        arrows.push(arrow);
        th.appendChild(btn);
        btn.addEventListener('click', () => {
          if (sortCol !== idx) {
            sortCol = idx;
            sortDir = 1;
          } else {
            sortDir = sortDir === 1 ? -1 : sortDir === -1 ? 0 : 1;
          }
          arrows.forEach((a, i) => {
            a.textContent = i === sortCol ? (sortDir === 1 ? '▲' : sortDir === -1 ? '▼' : '') : '';
          });
          const rows = sortDir === 0
            ? [...originalRows]
            : [...originalRows].sort((a, b) => {
                const av = (a.cells[idx]?.textContent ?? '').trim();
                const bv = (b.cells[idx]?.textContent ?? '').trim();
                return av.localeCompare(bv, undefined, { numeric: true, sensitivity: 'base' }) * sortDir;
              });
          tbody.replaceChildren(...rows);
        });
      });
    }
  };

  // 4. Sidebar active link scroll
  const showActiveFile = () => {
    const sidebar = document.querySelector('.sidebar');
    const link = sidebar?.querySelector('nav a.active');
    if (!link || sidebar.scrollHeight <= sidebar.clientHeight) return;
    const offset = link.getBoundingClientRect().top - sidebar.getBoundingClientRect().top;
    sidebar.scrollTop += offset - sidebar.clientHeight / 2;
  };

  // 5. Sidebar build stamp
  const showBuildStamp = () => {
    const el = document.getElementById('docs-build');
    const build = window.docsBuild;
    if (!el || !build) return;
    el.replaceChildren(`PatentMine ${build.version}`, document.createElement('br'), `rendered ${build.rendered}`);
  };

  convertMermaidFences();
  showBuildStamp();
  showActiveFile();
  wireGlobalSearch();
  wireTables();
})();
