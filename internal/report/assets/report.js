(() => {
  // Theme toggle (persisted in localStorage)
  const themeBtn = document.getElementById('theme-toggle');
  const applyLabel = () => {
    const t = document.documentElement.dataset.theme || 'dark';
    themeBtn.textContent = t === 'dark' ? '☀ Light' : '☾ Dark';
  };
  const saved = localStorage.getItem('mz-theme');
  if (saved) document.documentElement.dataset.theme = saved;
  applyLabel();
  themeBtn.addEventListener('click', () => {
    const cur = document.documentElement.dataset.theme || 'dark';
    const next = cur === 'dark' ? 'light' : 'dark';
    document.documentElement.dataset.theme = next;
    localStorage.setItem('mz-theme', next);
    applyLabel();
    renderTreemap(); // re-render so tile-stroke color matches new theme
  });

  // Search filter: dim cards whose text doesn't contain the query.
  const searchInput = document.getElementById('search');
  const targets = Array.from(document.querySelectorAll('[data-search-target]'));
  searchInput.addEventListener('input', (e) => {
    const q = e.target.value.trim().toLowerCase();
    targets.forEach(el => {
      if (!q) { el.classList.remove('dim'); return; }
      const text = el.textContent.toLowerCase();
      el.classList.toggle('dim', !text.includes(q));
    });
  });

  // Models treemap (squarified) — fed by inline JSON from Go.
  const tmEl = document.getElementById('treemap');
  if (!tmEl) return;
  const data = window.MEZZANINE_TREEMAP || [];

  function renderTreemap() {
    while (tmEl.firstChild) tmEl.removeChild(tmEl.firstChild);
    const w = tmEl.clientWidth || 800;
    const h = tmEl.clientHeight || 320;
    tmEl.setAttribute('viewBox', `0 0 ${w} ${h}`);

    const items = data.filter(d => d.size > 0);
    if (!items.length) {
      const t = document.createElementNS('http://www.w3.org/2000/svg', 'text');
      t.setAttribute('x', w/2); t.setAttribute('y', h/2);
      t.setAttribute('text-anchor', 'middle');
      t.style.fill = 'var(--muted)';
      t.textContent = 'No models on disk.';
      tmEl.appendChild(t);
      return;
    }
    const tiles = squarify(items, {x: 0, y: 0, w, h});
    for (const t of tiles) {
      const g = document.createElementNS('http://www.w3.org/2000/svg', 'g');
      const rect = document.createElementNS('http://www.w3.org/2000/svg', 'rect');
      rect.setAttribute('x', t.x); rect.setAttribute('y', t.y);
      rect.setAttribute('width', t.w); rect.setAttribute('height', t.h);
      rect.setAttribute('fill', t.item.color || '#888');
      const title = document.createElementNS('http://www.w3.org/2000/svg', 'title');
      title.textContent = `${t.item.name}\n${t.item.host}\n${fmtBytes(t.item.size)}`;
      g.appendChild(title);
      g.appendChild(rect);
      if (t.w >= 80 && t.h >= 18) {
        const txt = document.createElementNS('http://www.w3.org/2000/svg', 'text');
        txt.setAttribute('x', t.x + 6); txt.setAttribute('y', t.y + 15);
        txt.textContent = t.item.name;
        g.appendChild(txt);
      }
      if (t.w >= 80 && t.h >= 34) {
        const sub = document.createElementNS('http://www.w3.org/2000/svg', 'text');
        sub.setAttribute('x', t.x + 6); sub.setAttribute('y', t.y + 28);
        sub.setAttribute('class', 'sub');
        sub.textContent = `${fmtBytes(t.item.size)} · ${t.item.host}`;
        g.appendChild(sub);
      }
      tmEl.appendChild(g);
    }
  }

  function squarify(items, container) {
    const sorted = items.slice().sort((a, b) => b.size - a.size);
    const total = sorted.reduce((s, i) => s + i.size, 0);
    const area = container.w * container.h;
    const weights = sorted.map(i => i.size * area / total);
    const tiles = [];
    let rect = {...container};
    let remW = weights.slice(), remI = sorted.slice();
    while (remW.length) {
      const short = Math.min(rect.w, rect.h);
      if (short <= 0) break;
      let row = [remW[0]], rowItems = [remI[0]], i = 1;
      while (i < remW.length) {
        const cand = row.concat([remW[i]]);
        if (worst(cand, short) > worst(row, short)) break;
        row = cand; rowItems.push(remI[i]); i++;
      }
      rect = placeRow(row, rowItems, rect, tiles);
      remW = remW.slice(i); remI = remI.slice(i);
    }
    return tiles;
  }
  function worst(row, w) {
    const sum = row.reduce((s, v) => s + v, 0);
    if (sum === 0) return Infinity;
    const mx = Math.max.apply(null, row), mn = Math.min.apply(null, row);
    const s2 = sum*sum, w2 = w*w;
    return Math.max(w2*mx/s2, s2/(w2*mn));
  }
  function placeRow(row, items, r, out) {
    const sum = row.reduce((s, v) => s + v, 0);
    if (r.w >= r.h) {
      const rowW = sum / r.h;
      let y = r.y;
      for (let i = 0; i < row.length; i++) {
        const h = row[i] / rowW;
        out.push({item: items[i], x: r.x, y, w: rowW, h});
        y += h;
      }
      return {x: r.x + rowW, y: r.y, w: r.w - rowW, h: r.h};
    }
    const rowH = sum / r.w;
    let x = r.x;
    for (let i = 0; i < row.length; i++) {
      const w = row[i] / rowH;
      out.push({item: items[i], x, y: r.y, w, h: rowH});
      x += w;
    }
    return {x: r.x, y: r.y + rowH, w: r.w, h: r.h - rowH};
  }

  function fmtBytes(b) {
    if (b < 1024) return b + ' B';
    const u = ['KB','MB','GB','TB','PB'];
    let v = b/1024, i = 0;
    while (v >= 1024 && i < u.length-1) { v /= 1024; i++; }
    if (v < 10) return v.toFixed(2) + ' ' + u[i];
    if (v < 100) return v.toFixed(1) + ' ' + u[i];
    return Math.round(v) + ' ' + u[i];
  }

  window.addEventListener('resize', renderTreemap);
  renderTreemap();
})();
