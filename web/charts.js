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

export function dot(r, [lo, hi], label) {
  const W = 320, H = 26, x = v => ((v - lo) / (hi - lo)) * W;
  const g = s('svg', { viewBox: `0 0 ${W} ${H}`, class: 'dot', role: 'img', 'aria-label': label });
  const clear = Math.abs(r.mean) > r.ci;
  g.append(s('line', { x1: x(0), x2: x(0), y1: 0, y2: H, stroke: '#53605b', 'stroke-width': 1 }));
  g.append(s('line', { x1: x(r.mean - r.ci), x2: x(r.mean + r.ci), y1: H / 2, y2: H / 2, stroke: clear ? '#d9b25f' : '#87938e', 'stroke-width': 2, 'stroke-linecap': 'round' }));
  g.append(s('circle', { cx: x(r.mean), cy: H / 2, r: 5, fill: clear ? '#d9b25f' : '#87938e', stroke: '#101514', 'stroke-width': 2 }));
  g.append(s('rect', { width: W, height: H, fill: 'transparent' }));
  hover(g, label);
  return g;
}

// line is a 0..1 line over steps with a crosshair; pick is called on click.
export function line(points, o) {
  const W = 1360, H = 180, L = 44, R = 12, T = 12, B = 26;
  const x = i => L + (i / Math.max(1, o.count - 1)) * (W - L - R), y = v => T + (1 - v) * (H - T - B);
  const g = s('svg', { viewBox: `0 0 ${W} ${H}`, class: 'line', role: 'img', 'aria-label': o.label });
  [0, 0.5, 1].forEach(v => {
    g.append(s('line', { x1: L, x2: W - R, y1: y(v), y2: y(v), stroke: v === 0.5 ? '#46534e' : '#2a3431' }));
    g.append(s('text', { x: L - 8, y: y(v) + 4, 'text-anchor': 'end', class: 'axis' }, v * 100 + '%'));
  });
  o.ticks.forEach(t => g.append(s('text', { x: x(t.at), y: H - 6, 'text-anchor': 'middle', class: 'axis' }, t.text)));
  g.append(s('path', { d: points.map((p, i) => (i ? 'L' : 'M') + x(p.at).toFixed(1) + ' ' + y(p.v).toFixed(1)).join(''), fill: 'none', stroke: '#d9b25f', 'stroke-width': 2, 'stroke-linejoin': 'round' }));
  if (o.now !== undefined) g.append(s('line', { x1: x(o.now), x2: x(o.now), y1: T, y2: H - B, stroke: '#ece7da', 'stroke-width': 1, 'stroke-dasharray': '3 3' }));
  const cross = s('circle', { r: 5, fill: '#d9b25f', stroke: '#101514', 'stroke-width': 2, visibility: 'hidden' });
  const hit = s('rect', { x: L, y: 0, width: W - L - R, height: H, fill: 'transparent', style: 'cursor:pointer' });
  g.append(cross, hit);
  const near = e => {
    const b = g.getBoundingClientRect(), at = ((e.clientX - b.left) / b.width) * W;
    return points.reduce((a, p) => (Math.abs(x(p.at) - at) < Math.abs(x(a.at) - at) ? p : a), points[0]);
  };
  if (points.length) {
    hover(hit, e => { const p = near(e); cross.setAttribute('cx', x(p.at)); cross.setAttribute('cy', y(p.v)); cross.setAttribute('visibility', 'visible'); return p.text; });
    hit.addEventListener('pointerleave', () => cross.setAttribute('visibility', 'hidden'));
    hit.addEventListener('click', e => o.pick && o.pick(near(e).at));
  }
  return g;
}
