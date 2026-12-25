import { el } from './table.js';

const NS = 'http://www.w3.org/2000/svg';
const s = (tag, attrs, text) => {
  const e = document.createElementNS(NS, tag);
  for (const k in attrs) e.setAttribute(k, attrs[k]);
  if (text !== undefined) e.textContent = text;
  return e;
};

let tip;
export function hover(target, html) {
  const move = e => {
    if (!tip) { tip = el('<div class="tip"></div>'); document.body.append(tip); }
    tip.innerHTML = typeof html === 'function' ? html(e) : html;
    tip.style.display = 'block';
    const r = tip.getBoundingClientRect();
    tip.style.left = Math.min(innerWidth - r.width - 8, e.clientX + 14) + 'px';
    tip.style.top = Math.max(8, e.clientY - r.height - 12) + 'px';
  };
  target.addEventListener('pointermove', move);
  target.addEventListener('pointerleave', () => { if (tip) tip.style.display = 'none'; });
}
export const hideTip = () => { if (tip) tip.style.display = 'none'; };

// dotPlot draws a mean with its 95% interval on a shared scale; the zero line is
// marked. Clear effects are gold, unclear ones grey.
export function range(rows) {
  let lo = 0, hi = 0;
  rows.forEach(r => { lo = Math.min(lo, r.mean - r.ci); hi = Math.max(hi, r.mean + r.ci); });
  const pad = (hi - lo) * 0.06 || 0.1;
  return [lo - pad, hi + pad];
}

// more are the same effect at other table sizes, drawn as small numbers.
export function dot(r, [lo, hi], label, more = []) {
  const W = 320, H = more.length ? 38 : 26, x = v => ((v - lo) / (hi - lo)) * W;
  const g = s('svg', { viewBox: `0 0 ${W} ${H}`, class: more.length ? 'dot tall' : 'dot', role: 'img', 'aria-label': label });
  const clear = Math.abs(r.mean) > r.ci;
  g.append(s('line', { x1: x(0), x2: x(0), y1: 0, y2: H, stroke: '#53605b', 'stroke-width': 1 }));
  g.append(s('line', { x1: x(r.mean - r.ci), x2: x(r.mean + r.ci), y1: H / 2, y2: H / 2, stroke: clear ? '#d9b25f' : '#87938e', 'stroke-width': 2, 'stroke-linecap': 'round' }));
  g.append(s('circle', { cx: x(r.mean), cy: H / 2, r: 5, fill: clear ? '#d9b25f' : '#87938e', stroke: '#101514', 'stroke-width': 2 }));
  more.forEach((m, i) => g.append(s('text', { x: x(m.mean), y: i ? H - 1 : 10, class: 'axis', 'text-anchor': 'middle' }, m.players)));
  g.append(s('rect', { width: W, height: H, fill: 'transparent' }));
  hover(g, label);
  return g;
}

// lines draws chances over steps, from o.low to o.high (0 to 1), with a crosshair.
// series: { name, points: [{ at, v, ci, text }], color, width, end }; marks: { at, v, text }
// o.pick is called with the step on a click, o.show writes the values.
export function lines(series, o) {
  const W = o.width ?? 1360, H = o.height ?? 180, show = o.show ?? (v => Math.round(v * 100) + '%'), L = 44, R = o.right ?? 12, T = 14, B = o.ticks ? 26 : 8;
  const x = i => L + (i / Math.max(1, o.count - 1)) * (W - L - R), lo = o.low ?? 0, hi = o.high ?? 1, y = v => T + (1 - (v - lo) / (hi - lo)) * (H - T - B);
  const g = s('svg', { viewBox: `0 0 ${W} ${H}`, class: 'line', role: 'img', 'aria-label': o.label });
  [lo, (lo + hi) / 2, hi].forEach((v, i) => {
    g.append(s('line', { x1: L, x2: W - R, y1: y(v), y2: y(v), stroke: i === 1 ? '#46534e' : '#2a3431' }));
    g.append(s('text', { x: L - 8, y: y(v) + 4, 'text-anchor': 'end', class: 'axis' }, show(v)));
  });
  (o.ticks ?? []).forEach(t => g.append(s('text', { x: x(t.at), y: H - 6, 'text-anchor': 'middle', class: 'axis' }, t.text)));
  if (o.now !== undefined) g.append(s('line', { x1: x(o.now), x2: x(o.now), y1: T, y2: H - B, stroke: '#ece7da', 'stroke-width': 1, 'stroke-dasharray': '3 3' }));
  const ends = [];
  series.forEach(l => {
    g.append(s('path', { d: l.points.map((p, i) => (i ? (l.step ? `H${x(p.at).toFixed(1)}V` : `L${x(p.at).toFixed(1)} `) : `M${x(p.at).toFixed(1)} `) + y(p.v).toFixed(1)).join(''), fill: 'none', stroke: l.color ?? '#d9b25f', 'stroke-width': l.width ?? 2, 'stroke-linejoin': 'round', 'stroke-linecap': 'round' }));
    l.points.filter(p => p.ci !== undefined).forEach(p => {
      g.append(s('line', { x1: x(p.at), x2: x(p.at), y1: y(p.v - p.ci), y2: y(p.v + p.ci), stroke: l.color, 'stroke-width': 1.5 }));
      g.append(s('circle', { cx: x(p.at), cy: y(p.v), r: 5, fill: l.color, stroke: INK.room, 'stroke-width': 2 }));
    });
    const last = l.points.at(-1);
    if (l.end && last) ends.push({ y: y(last.v), l });
  });
  ends.sort((a, b) => a.y - b.y).forEach((e, i) => { // labels keep a line's distance
    if (i) e.y = Math.max(e.y, ends[i - 1].y + 15);
    g.append(s('text', { x: W - R + 8, y: e.y + 4, class: 'axis strong' }, e.l.end));
  });
  (o.marks ?? []).forEach(m => {
    g.append(s('circle', { cx: x(m.at), cy: y(m.v), r: 5, fill: m.color ?? '#d9b25f', stroke: INK.panel, 'stroke-width': 2 }));
    if (m.text) g.append(s('text', { x: x(m.at), y: y(m.v) + (m.v > 0.75 ? 20 : -11), 'text-anchor': 'middle', class: 'axis strong' }, m.text));
  });
  const cross = s('circle', { r: 5, fill: series[0]?.color ?? '#d9b25f', stroke: INK.panel, 'stroke-width': 2, visibility: 'hidden' });
  const hit = s('rect', { x: L, y: 0, width: W - L - R, height: H, fill: 'transparent', style: 'cursor:pointer' });
  g.append(cross, hit);
  const main = series[0]?.points ?? [];
  const step = e => { const b = g.getBoundingClientRect(); return ((((e.clientX - b.left) / b.width) * W - L) / (W - L - R)) * (o.count - 1); };
  const near = e => { const at = step(e); return main.reduce((a, p) => (Math.abs(p.at - at) < Math.abs(a.at - at) ? p : a), main[0]); };
  if (main.length) {
    hover(hit, e => { const p = near(e); cross.setAttribute('cx', x(p.at)); cross.setAttribute('cy', y(p.v)); cross.setAttribute('visibility', 'visible'); return o.tip ? o.tip(p.at) : p.text; });
    hit.addEventListener('pointerleave', () => cross.setAttribute('visibility', 'hidden'));
    hit.addEventListener('click', e => o.pick && o.pick(near(e).at));
  }
  return g;
}

// --- roles have fixed colours: landlord gold, friends red, peasants blue -------

export const INK = { gold: '#c2932f', red: '#cf4a3a', blue: '#3f8fd6', grey: '#6f7d77', faint: '#2a3431', dim: '#9aa8a2', text: '#ece7da', room: '#101514', panel: '#171e1c' };

const svg = (W, H, cls, label) => s('svg', { viewBox: `0 0 ${W} ${H}`, class: cls, role: 'img', 'aria-label': label });
const nice = top => { const p = 10 ** Math.floor(Math.log10(top)); return [1, 2, 2.5, 5, 10].map(k => k * p).find(k => k >= top); };

// bars draws one horizontal bar per row, with an optional marked value.
// rows: { name, note, value, tip, on }
export function bars(rows, o) {
  const W = 640, L = o.left ?? 150, R = 58, step = 34, T = o.mark ? 22 : 4, H = T + rows.length * step + 4;
  const top = o.top ?? nice(Math.max(...rows.map(r => r.value), o.mark?.at ?? 0) * 1.05 || 1);
  const x = v => L + (v / top) * (W - L - R);
  const g = svg(W, H, 'chart', o.label);
  rows.forEach((r, i) => {
    const y = T + i * step, w = Math.max(1, x(r.value) - L);
    g.append(s('text', { x: L - 12, y: y + (r.note ? 14 : 20), 'text-anchor': 'end', class: 'name' }, r.name));
    if (r.note) g.append(s('text', { x: L - 12, y: y + 28, 'text-anchor': 'end', class: 'axis' }, r.note));
    g.append(s('path', { d: `M${L} ${y + 8}h${Math.max(0, w - 4)}q4 0 4 4v10q0 4 -4 4h${-Math.max(0, w - 4)}z`, fill: r.on === false ? INK.grey : INK.gold }));
    g.append(s('text', { x: L + w + 8, y: y + 21, class: 'value' }, o.show(r.value, r)));
    const hit = s('rect', { x: 0, y, width: W, height: step, fill: 'transparent' });
    if (r.tip) hover(hit, r.tip);
    g.append(hit);
  });
  g.append(s('line', { x1: L, x2: L, y1: T, y2: H, stroke: '#46534e' }));
  if (o.mark) {
    g.append(s('line', { x1: x(o.mark.at), x2: x(o.mark.at), y1: T - 4, y2: H, stroke: INK.dim, 'stroke-width': 1.5, 'stroke-dasharray': '6 4' }));
    g.append(s('text', { x: x(o.mark.at), y: T - 9, 'text-anchor': 'middle', class: 'axis' }, o.mark.text));
  }
  return g;
}

// columns draws one upright bar per value, over a ghost of an earlier run.
// cols: { name, value, ghost, tip }
export function columns(cols, o) {
  const W = o.width ?? 640, H = 220, L = 40, R = 8, T = 22, B = 26;
  const top = nice(Math.max(...cols.map(c => Math.max(c.value, c.ghost ?? 0)), 1e-9));
  const y = v => T + (1 - v / top) * (H - T - B), slot = (W - L - R) / cols.length, w = Math.min(24, slot - 2);
  const g = svg(W, H, 'chart', o.label);
  [0, 0.5, 1].forEach(k => {
    g.append(s('line', { x1: L, x2: W - R, y1: y(k * top), y2: y(k * top), stroke: k ? INK.faint : '#46534e' }));
    g.append(s('text', { x: L - 8, y: y(k * top) + 4, 'text-anchor': 'end', class: 'axis' }, o.show(k * top)));
  });
  const box = (c, v, fill) => {
    const x0 = L + c * slot + (slot - w) / 2, h = y(0) - y(v), r = Math.min(4, h);
    return s('path', { d: `M${x0} ${y(0)}v${-(h - r)}q0 ${-r} ${r} ${-r}h${w - 2 * r}q${r} 0 ${r} ${r}v${h - r}z`, fill });
  };
  cols.forEach((c, i) => {
    if (c.value > 0) g.append(box(i, c.value, INK.gold));
    if (c.ghost !== undefined) g.append(s('line', { x1: L + i * slot + (slot - w) / 2 - 1, x2: L + i * slot + (slot + w) / 2 + 1, y1: y(c.ghost), y2: y(c.ghost), stroke: INK.text, 'stroke-width': 2 }));
    if (c.name !== '') g.append(s('text', { x: L + (i + 0.5) * slot, y: H - 7, 'text-anchor': 'middle', class: c.strong ? 'axis strong' : 'axis' }, c.name));
    const hit = s('rect', { x: L + i * slot, y: T, width: slot, height: H - T, fill: 'transparent' });
    if (c.tip) hover(hit, c.tip);
    g.append(hit);
  });
  if (o.mark) {
    const x = L + o.mark.at * slot;
    g.append(s('line', { x1: x, x2: x, y1: T - 4, y2: H - B, stroke: INK.dim, 'stroke-width': 1.5, 'stroke-dasharray': '6 4' }));
    g.append(s('text', { x: x + 6, y: T + 4, class: 'axis' }, o.mark.text));
  }
  return g;
}

// heat is a table coloured by value, 0..1, in one hue.
const GREENS = ['#15241f', '#17382d', '#1b4d3c', '#20644c', '#267c5d', '#2f9670', '#45b187'];
export const green = v => GREENS[Math.max(0, Math.min(GREENS.length - 1, Math.round(v * (GREENS.length - 1))))];
export function heat(rows, cols, cell, o) {
  const t = el(`<table class="heat"><thead><tr><th></th>${cols.map(c => `<th>${c}</th>`).join('')}</tr></thead><tbody></tbody></table>`);
  rows.forEach((r, i) => {
    const tr = el(`<tr><th>${r}</th></tr>`);
    cols.forEach((_, k) => {
      const c = cell(i, k), td = el(`<td>${c ? o.show(c.value) : ''}</td>`);
      if (c) { td.style.background = green(c.value / (o.top ?? 1)); if (c.value / (o.top ?? 1) >= 0.75) td.style.color = '#08211a'; hover(td, c.tip); }
      tr.append(td);
    });
    t.querySelector('tbody').append(tr);
  });
  return t;
}

// lean styles a cell that holds a gain or a loss, v from -1 to 1: gold for more,
// blue for less, grey around nothing.
export const lean = v => `background: color-mix(in srgb, ${v < 0 ? INK.blue : INK.gold} ${Math.round(Math.min(1, Math.abs(v)) * 92)}%, #1f2725); color: ${Math.abs(v) > 0.78 ? '#0b0f0e' : INK.text}`;

// --- characters have a colour each; this order keeps neighbours in a stack apart

export const WHO = { Mei: '#a3aea9', Ana: '#338ced', Bo: '#e76624', Jun: '#00a888', Kai: '#d28e05', Ivy: '#e24d8b', Lin: '#0aac23', Sun: '#9887ef', Raj: '#eb6263' };

// areas stacks shares that add up to 1. rows: one list of shares per step.
export function areas(rows, who, o) {
  const W = 1360, H = 280, L = 44, R = 96, T = 18, B = 26;
  const x = i => L + (i / (o.count - 1)) * (W - L - R), y = v => T + (1 - v) * (H - T - B);
  const g = svg(W, H, 'line', o.label);
  const low = rows.map(() => 0);
  who.forEach((p, k) => {
    const from = [...low];
    rows.forEach((r, i) => { low[i] += r[k]; });
    const up = rows.map((_, i) => `${x(i).toFixed(1)} ${y(low[i]).toFixed(1)}`), down = rows.map((_, i) => `${x(i).toFixed(1)} ${y(from[i]).toFixed(1)}`).reverse();
    g.append(s('path', { d: `M${up.join('L')}L${down.join('L')}Z`, fill: p.color, stroke: INK.room, 'stroke-width': 1.5, 'stroke-linejoin': 'round' }));
    const share = rows.at(-1)[k];
    if (share >= 0.06) g.append(s('text', { x: x(rows.length - 1) + 9, y: y(from.at(-1) + share / 2) + 4, class: 'axis strong' }, `${p.name} ${Math.round(share * 100)}%`));
  });
  [0, 0.5, 1].forEach(v => g.append(s('text', { x: L - 8, y: y(v) + 4, 'text-anchor': 'end', class: 'axis' }, v * 100 + '%')));
  o.ticks.forEach(t => g.append(s('text', { x: x(t.at), y: H - 6, 'text-anchor': 'middle', class: 'axis' }, t.text)));
  (o.marks ?? []).forEach(m => {
    g.append(s('line', { x1: x(m.at), x2: x(m.at), y1: T, y2: H - B, stroke: INK.text, 'stroke-dasharray': '3 3' }));
    g.append(s('text', { x: x(m.at), y: T - 5, 'text-anchor': 'middle', class: 'axis strong' }, m.text));
  });
  const line = s('line', { y1: T, y2: H - B, stroke: INK.text, visibility: 'hidden' }), hit = s('rect', { x: L, y: T, width: W - L - R, height: H - T - B, fill: 'transparent' });
  g.append(line, hit);
  hover(hit, e => {
    const b = g.getBoundingClientRect(), i = Math.max(0, Math.min(rows.length - 1, Math.round((((e.clientX - b.left) / b.width) * W - L) / (W - L - R) * (o.count - 1))));
    line.setAttribute('x1', x(i)); line.setAttribute('x2', x(i)); line.setAttribute('visibility', 'visible');
    return o.tip(i);
  });
  hit.addEventListener('pointerleave', () => line.setAttribute('visibility', 'hidden'));
  return g;
}

// diverge draws bars to both sides of zero, with their 95% intervals.
// rows: { name, value, ci, tip }; o.colors are for more and for less than zero
export function diverge(rows, o) {
  const W = 640, L = o.left ?? 200, R = 12, step = 30, H = rows.length * step + 4, room = 52; // room for the numbers
  const [more, less] = o.colors ?? [INK.gold, INK.grey];
  const lo = Math.min(0, ...rows.map(r => r.value - r.ci)), hi = Math.max(0, ...rows.map(r => r.value + r.ci));
  const x0 = L + (lo < 0 ? room : 0), x1 = W - R - room, x = v => x0 + ((v - lo) / (hi - lo || 1)) * (x1 - x0);
  const g = svg(W, H, 'chart', o.label);
  rows.forEach((r, i) => {
    const y = i * step, a = x(Math.min(0, r.value)), b = x(Math.max(0, r.value)), up = r.value >= 0, w = Math.max(1, b - a), k = Math.min(4, w);
    g.append(s('text', { x: L - 12, y: y + 20, 'text-anchor': 'end', class: 'name plain' }, r.name));
    g.append(s('path', { d: up ? `M${a} ${y + 7}h${w - k}q${k} 0 ${k} ${k}v${16 - 2 * k}q0 ${k} ${-k} ${k}h${k - w}z` : `M${b} ${y + 7}h${k - w}q${-k} 0 ${-k} ${k}v${16 - 2 * k}q0 ${k} ${k} ${k}h${w - k}z`, fill: up ? more : less }));
    g.append(s('line', { x1: x(r.value - r.ci), x2: x(r.value + r.ci), y1: y + 15, y2: y + 15, stroke: INK.text, 'stroke-width': 1.5, opacity: 0.75 }));
    g.append(s('text', { x: up ? x(r.value + r.ci) + 8 : x(r.value - r.ci) - 8, y: y + 20, 'text-anchor': up ? 'start' : 'end', class: 'value' }, o.show(r.value)));
    const hit = s('rect', { x: 0, y, width: W, height: step, fill: 'transparent' });
    if (r.tip) hover(hit, r.tip);
    g.append(hit);
  });
  g.append(s('line', { x1: x(0), x2: x(0), y1: 0, y2: H, stroke: '#53605b' }));
  return g;
}

// dots puts a few means with their intervals on one scale, one lane each.
// marks: { name, mean, ci, color }
export function dots(marks, [lo, hi]) {
  const W = 300, lane = 16, H = marks.length * lane + 4, x = v => 40 + ((v - lo) / (hi - lo)) * (W - 80);
  const say = marks.map(m => `${m.name}: <b>${(m.mean < 0 ? '−' : '+') + Math.abs(m.mean).toFixed(2)}</b> ± ${m.ci.toFixed(2)}`).join('<br>');
  const g = svg(W, H, 'dots', say.replace(/<[^>]*>/g, ' '));
  g.append(s('line', { x1: x(0), x2: x(0), y1: 0, y2: H, stroke: '#53605b' }));
  marks.forEach((m, i) => {
    const y = 2 + (i + 0.5) * lane;
    g.append(s('line', { x1: x(m.mean - m.ci), x2: x(m.mean + m.ci), y1: y, y2: y, stroke: m.color, 'stroke-width': 2, 'stroke-linecap': 'round' }));
    g.append(s('circle', { cx: x(m.mean), cy: y, r: 5, fill: m.color, stroke: INK.room, 'stroke-width': 2 }));
    if (m.mean) g.append(s('text', { x: m.mean < 0 ? x(m.mean - m.ci) - 7 : x(m.mean + m.ci) + 7, y: y + 4, 'text-anchor': m.mean < 0 ? 'end' : 'start', class: 'axis strong' }, (m.mean < 0 ? '−' : '+') + Math.abs(m.mean).toFixed(2)));
  });
  hover(g, say);
  return g;
}

// bar is a small signed bar from a line; o.less is the room for less than nothing.
export function bar(v, top, tip, { show = v => (v < 0 ? '−' : '+') + Math.abs(v).toFixed(2), less = 80 } = {}) {
  const W = less + 140, H = 20, w = (Math.abs(v) / top) * 76, up = v >= 0;
  const g = svg(W, H, 'signed', tip);
  g.style.width = W + 'px';
  g.append(s('rect', { x: up ? less : less - w, y: 5, width: Math.max(1, w), height: 10, rx: 2, fill: up ? INK.gold : INK.grey }));
  g.append(s('line', { x1: less, x2: less, y1: 0, y2: H, stroke: '#53605b' }));
  g.append(s('text', { x: less + 88, y: 14.5, class: 'value' }, show(v)));
  hover(g, tip);
  return g;
}

// spark is a small line without axes; the last value is marked.
export function spark(values, label) {
  const W = 316, H = 54, lo = Math.min(...values), hi = Math.max(...values, lo + 1);
  const x = i => 4 + (i / (values.length - 1)) * (W - 12), y = v => H - 6 - ((v - lo) / (hi - lo)) * (H - 12);
  const g = svg(W, H, 'spark', label);
  g.append(s('path', { d: values.map((v, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)} ${y(v).toFixed(1)}`).join(''), fill: 'none', stroke: INK.gold, 'stroke-width': 2, 'stroke-linejoin': 'round' }));
  g.append(s('circle', { cx: x(values.length - 1), cy: y(values.at(-1)), r: 4, fill: INK.gold, stroke: INK.panel, 'stroke-width': 2 }));
  hover(g, `${label}: from ${values[0]} to ${values.at(-1)}, between ${lo} and ${hi}`);
  return g;
}
