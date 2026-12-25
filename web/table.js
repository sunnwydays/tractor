// Shared pieces: requests, cards, seats around the table.

let people;
// cast tells who is who when everybody plays a style of their own.
export const cast = () => (people ??= api('characters').then(l => Object.fromEntries(l.map(c => [c.name, c]))));
// report is everything the lab has measured.
export const report = () => fetch('data/report.json').then(r => r.json());
export const SUITS = ['♠', '♥', '♣', '♦'];
export const TRUMP = 4;

export const rankOf = c => (c >= 52 ? 0 : (c % 13) + 2);
export const suitOf = c => (c >= 52 ? -1 : Math.floor(c / 13));
export const rankName = r => ({ 11: 'J', 12: 'Q', 13: 'K', 14: 'A' }[r] || String(r));
export const isRed = c => c === 53 || suitOf(c) === 1 || suitOf(c) === 3;
export const pointsOf = c => ({ 5: 5, 10: 10, 13: 10 }[rankOf(c)] || 0);
export const cardName = c => (c === 53 ? 'Big joker' : c === 52 ? 'Small joker' : rankName(rankOf(c)) + SUITS[suitOf(c)]);
export const suitHTML = s => (s < 0 || s > 3 ? '无主' : `<span class="${s % 2 ? 'sred' : ''}">${SUITS[s]}</span>`);
export const cardHTML = c => (c >= 52 ? cardName(c) : rankName(rankOf(c)) + suitHTML(suitOf(c)));
export const pct = x => Math.round(x * 100) + '%';
export const signed = (x, d = 2) => (x < 0 ? '−' : '+') + Math.abs(x).toFixed(d);

export function el(html) {
  const t = document.createElement('template');
  t.innerHTML = html.trim();
  return t.content.firstElementChild;
}

export async function api(path, body) {
  const r = await fetch('/api/' + path, body === undefined ? {} : { method: 'POST', body: JSON.stringify(body) });
  const j = await r.json();
  if (!r.ok) throw new Error(j.error || r.statusText);
  return j;
}

let hide;
export function toast(text) {
  const t = document.getElementById('toast');
  t.textContent = text;
  t.classList.add('on');
  clearTimeout(hide);
  hide = setTimeout(() => t.classList.remove('on'), 3200);
}

export const sleep = ms => new Promise(r => setTimeout(r, ms));

export function card(c, st, tag = 'div') {
  const e = document.createElement(tag);
  const joker = c >= 52;
  e.className = 'card' + (isRed(c) ? ' red' : '') + (joker ? ' joker' : '') + (st && st.group && st.group[c] === TRUMP ? ' trump' : '');
  e.innerHTML = joker ? '<span class="r">JOKER</span><span class="m">★</span>'
    : `<span class="r">${rankName(rankOf(c))}</span><span class="s">${SUITS[suitOf(c)]}</span><span class="m">${SUITS[suitOf(c)]}</span>`;
  e.dataset.c = c;
  e.setAttribute('aria-label', cardName(c));
  return e;
}

export function cardRow(cards, st, cls = '') {
  const e = el(`<div class="row ${cls}"></div>`);
  sorted(cards, st).forEach(c => e.append(card(c, st)));
  return e;
}

// Hand order: trumps first, then the off suits with colours alternating, high to low.
export function sorted(cards, st, level) {
  const spot = [1, 2, 3, 4]; // ♠ ♥ ♣ ♦
  const key = c => {
    if (st && st.group && st.group.length) {
      const g = st.group[c];
      return (g === TRUMP ? 0 : spot[g] * 1000) + 100 - st.order[c] + suitOf(c) / 10;
    }
    if (c >= 52) return -c;
    if (rankOf(c) === level) return 10 + suitOf(c);
    if (rankOf(c) === 2) return 20 + suitOf(c);
    return spot[suitOf(c)] * 1000 + 100 - rankOf(c);
  };
  return [...cards].sort((a, b) => key(a) - key(b));
}

// Seats sit clockwise on an ellipse with seat 0 at the bottom.
export function place(i, n, rx, ry) {
  const a = Math.PI / 2 + (2 * Math.PI * i) / n;
  return [50 + rx * Math.cos(a), 50 + ry * Math.sin(a)];
}

export function callText(call) {
  return `${['', '1st', '2nd', '3rd'][call.ordinal]} ${cardHTML(call.card)} <span class="dim">${call.alive ? 'alive' : 'dead'}</span>`;
}

// drawFelt paints the seats, the trick and the middle of the table.
export function drawFelt(felt, st, o) {
  const n = st.cfg.players;
  felt.replaceChildren(...felt.querySelectorAll('.sheet, .seal')); // an open sheet stays
  for (let i = 0; i < n; i++) {
    if (i === 0 && o.human === 0) continue;
    const [x, y] = place(i, n, 43, 40);
    const role = st.landlord === i ? '<span class="badge" title="Landlord">庄</span>' : st.friends.includes(i) ? '<span class="badge friend" title="Friend">友</span>' : '';
    const voids = (st.voids[i] || []).map(g => (g === TRUMP ? 'trump' : suitHTML(g))).join(' ');
    const s = el(`<div class="seat" style="left:${x}%;top:${y}%"><div class="pod ${o.turn === i ? 'turn' : ''}">
      <div class="who">${role}${st.names[i]}</div>
      <div class="sub num">level ${rankName(st.levels[i])} · ${st.handN[i]} cards</div>
      ${st.points[i] ? `<div class="sub num">${st.points[i]} points</div>` : ''}
      ${voids ? `<div class="voids">out of ${voids}</div>` : ''}
      ${o.friend && st.landlord !== i ? `<div class="susp"><i style="width:${o.friend[i] * 100}%"></i></div>` : ''}
    </div></div>`);
    if (o.why) o.why(s, i);
    felt.append(s);
  }
  for (const p of o.trick) {
    const [x, y] = place(p.seat, n, 25, 22);
    const s = el(`<div class="spot ${p.seat === o.best ? 'best' : ''} ${p.cards.length > 5 ? 'many' : ''} ${p.seat === o.fresh ? 'fresh' : ''}" style="left:${x}%;top:${y}%;--dx:${(place(p.seat, n, 43, 40)[0] - x) * 4}px;--dy:${(place(p.seat, n, 43, 40)[1] - y) * 3}px"></div>`);
    if (p.tag) s.append(el(`<span class="tag">${p.tag}</span>`));
    s.append(cardRow(p.cards, st));
    felt.append(s);
  }
  if (o.mid) felt.append(el(`<div class="mid">${o.mid}</div>`));
}

// Points that will count for the peasants unless a hidden friend holds them.
export const loosePoints = st => st.points.reduce((s, p, i) => s + (i === st.landlord || st.friends.includes(i) ? 0 : p), 0);

// markOf is the lead of the landlord's side from which it pays to join them. They
// win more rounds with some numbers of players than with others.
export const markOf = players => ({ 7: 40, 8: 0, 9: 20 })[players];

// leadOf is how many points more the landlord's side has than everybody else, with
// those on the table for whoever is winning them. It is for a player who could
// still join either side and leaves out their own.
export function leadOf(st) {
  const theirs = i => i === st.landlord || st.friends.includes(i) || st.slots.includes(i);
  return st.points.reduce((s, p, i) => s + (theirs(i) ? p : i ? -p : 0), st.trick.length ? (theirs(st.best) ? st.trickPts : -st.trickPts) : 0);
}

// balance shows that lead on a scale, and what it means for a called card.
export function balance(st) {
  const lead = leadOf(st), n = st.cfg.players, mark = markOf(n), at = x => ((Math.max(-100, Math.min(150, x)) + 100) / 250) * 100;
  const say = lead ? `${lead > 0 ? 'The landlord’s side leads' : 'The peasants lead'} by <b class="num">${Math.abs(lead)}</b> points${st.trick.length ? ', counting this trick' : ''}.` : 'Neither side leads.';
  const rule = lead >= mark ? `With ${n} players that is enough: show your card and join them.` : `With ${n} players, keep your card ${mark ? `until the landlord’s side leads by ${mark}` : 'while the landlord’s side is behind'}.`;
  return el(`<div class="balance"><div class="track num" aria-hidden="true"><i style="width:${at(mark)}%"></i><b style="left:${at(lead)}%"></b>${[...new Set([0, mark])].map(x => `<small style="left:${at(x)}%">${x}</small>`).join('')}</div>
    <div>${say} ${rule}</div></div>`);
}

export function trumpLine(st) {
  if (!st.rank) return '';
  const target = st.cfg.rows[3];
  return `<div class="big">${rankName(st.rank)} ${suitHTML(st.suit)}</div><div class="calls">${st.solo ? 'Going solo' : st.calls.map((c, i) => callText(c) + (st.slots[i] >= 0 ? ` → ${st.names[st.slots[i]]}` : '')).join('<br>')}</div>
    <div class="calls num" title="Points won by everyone not known to be on the landlord's team">Peasants <b>${loosePoints(st)}</b> of ${target}</div>`;
}

// How a player's behaviour reads, by tell: the words for n of them.
const TELLS = {
  fed: n => `gave ${n} points to the landlord's side`,
  starved: n => `kept points from the landlord's side${times(n)}`,
  took: n => `took a trick from the landlord's side${times(n)}`,
  fedOther: n => `gave ${n} points to somebody else`,
  tookOther: n => `took a trick from somebody else${times(n)}`,
  passed: n => `followed the called suit without a called card${times(n)}`,
  ledTrump: n => `led trumps${times(n)}`,
  ledCalled: n => `led the called suit without a called card${times(n)}`,
  ledOther: n => `led another suit${times(n)}`,
};
const times = n => (n > 1 ? ` ${n} times` : '');

// reasons lists what speaks for and against a seat being a hidden friend.
export function reasons(tells, weights) {
  const list = weights.map((w, i) => ({ text: TELLS[w.name](tells[i]), odds: w.weight * tells[i] })).filter(r => Math.abs(r.odds) > 0.09).sort((a, b) => Math.abs(b.odds) - Math.abs(a.odds));
  return list.length ? list.map(r => `<div><b class="${r.odds > 0 ? 'for' : 'against'}">${r.odds > 0 ? '▲' : '▼'}</b> ${r.text}</div>`).join('') : '<div class="dim">Nothing they did gives them away yet.</div>';
}

// seal stamps a role on a seat for a moment: it has just come out.
export function seal(felt, n, p, mark, kind) {
  const [x, y] = p ? place(p, n, 43, 40) : [50, 90], e = el(`<div class="seal ${kind}" style="left:${x}%;top:${y}%">${mark}</div>`);
  felt.append(e);
  setTimeout(() => e.remove(), 1500);
}

// counter lists the cards the human can't see, by type.
export function counter(st, unseen) {
  const left = unseen ?? st.seen.map((k, c) => st.cfg.decks - k - st.hand.filter(x => x === c).length - (st.buried || []).filter(x => x === c).length);
  const ranks = [14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2];
  let pts = 0;
  left.forEach((k, c) => { pts += k * pointsOf(c); });
  const cell = c => `<td class="k${left[c]} ${st.group[c] === TRUMP ? 'tr' : ''}" title="${cardName(c)}: ${left[c]} not seen">${left[c] || '·'}</td>`;
  const trumps = left.reduce((s, k, c) => s + (st.group[c] === TRUMP ? k : 0), 0);
  return el(`<section><h3>Cards you can't see</h3><table class="counter"><tr><th></th>${ranks.map(r => `<th>${rankName(r)}</th>`).join('')}</tr>
    ${[0, 1, 2, 3].map(s => `<tr><th>${suitHTML(s)}</th>${ranks.map(r => cell(s * 13 + r - 2)).join('')}</tr>`).join('')}</table>
    <div class="dim" style="font-size:13px;margin-top:6px">${trumps} trumps, ${left[53]} big and ${left[52]} small jokers, ${pts} points still hidden</div></section>`);
}
