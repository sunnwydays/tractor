import { api, el, pct, rankName, toast } from './table.js';
import { bars, columns, heat, hideTip, hover, INK } from './charts.js';
import { idea } from './odds.js';

const LEVELS = [3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14];
const NS = 'http://www.w3.org/2000/svg';

// Matches plays whole matches between characters, on any house rules.
export function matches(root) {
  let src = null, people = [], who = [], before = null, sum = null, race = null, frame = 0, alive = true;
  const page = el(`<div class="doc wider"><h1>Matches</h1>
    <p>A match runs from level 3 until somebody wins as landlord at A. Choose who sits down and which house rules apply, then play a few thousand of them.</p>
    <form class="exp"><div class="cols"><label>Players <select name="players"><option>7</option><option>8</option><option>9</option></select></label>
      <label>Peasants win from <select name="target">${[100, 105, 110, 115, 120, 125, 130, 140].map(t => `<option value="${t}" ${t === 120 ? 'selected' : ''}>${t} points</option>`).join('')}</select></label>
      <label>Start at <select name="start">${LEVELS.slice(0, 9).map(l => `<option value="${l}">${rankName(l)}</option>`).join('')}</select></label>
      <label class="tick"><input type="checkbox" name="defend" checked> 10, J and A must be defended</label>
      <label class="tick"><input type="checkbox" name="jpenalty" checked> Losing at J throws you back</label></div>
      <div class="people"></div>
      <div class="cols"><label>Matches <select name="n"><option value="1000">1,000</option><option value="5000">5,000</option><option value="20000">20,000</option></select></label><button class="main">Play them</button><span class="dim prog num" aria-live="polite"></span></div></form>
    <div class="results"></div></div>`);
  root.append(page);
  const form = page.querySelector('form'), table = page.querySelector('.people'), out = page.querySelector('.results'), prog = page.querySelector('.prog');

  const seat = i => {
    const c = people.find(p => p.name === who[i]);
    const box = el(`<div class="person"><select aria-label="Seat ${i + 1}">${people.map(p => `<option ${p.name === who[i] ? 'selected' : ''}>${p.name}</option>`).join('')}</select><b>${c.style}</b><span class="dim">${c.about}</span></div>`);
    box.querySelector('select').onchange = e => { who[i] = e.target.value; draw(); };
    return box;
  };
  const draw = () => {
    const n = +form.players.value;
    while (who.length < n) who.push(people.find(p => !who.includes(p.name))?.name ?? 'Mei');
    who.length = n;
    table.replaceChildren(...who.map((_, i) => seat(i)));
  };
  form.players.onchange = draw;

  // Two players can share a character, so results are named by seat order.
  const label = i => { const same = who.slice(0, i).filter(x => x === who[i]).length; return who[i] + (same ? ' ' + (same + 1) : ''); };
  const query = extra => new URLSearchParams({ who: who.join(','), target: form.target.value, start: form.start.value, defend: +form.defend.checked, jpenalty: +form.jpenalty.checked, ...extra });

  form.onsubmit = e => {
    e.preventDefault();
    if (src) src.close();
    before = sum; sum = null;
    const names = who.map((_, i) => label(i)), rules = query({});
    out.replaceChildren(...sections());
    const mine = src = new EventSource('/api/matches?' + query({ n: form.n.value, seed: Math.floor(Math.random() * 1e6) }));
    src.onmessage = m => {
      const p = JSON.parse(m.data);
      if (p.error) { toast(p.error); mine.close(); return; }
      if (!p.sum.n) return;
      prog.textContent = `${p.done.toLocaleString('en')} of ${p.n.toLocaleString('en')}, ${p.seconds.toFixed(0)} s`;
      sum = { ...p.sum, names };
      show(sum);
      if (p.done >= p.n) mine.close();
    };
    src.onerror = () => { mine.close(); if (alive && !sum) toast('The run stopped. Is the server still running?'); };
    run(rules, names);
  };

  const sections = () => [
    el('<div class="tiles"></div>'),
    el(`<section class="two"><div><h2>Who wins the match</h2><div class="who"></div></div><div><h2>One match, round by round</h2><div class="race"></div></div></section>`),
    el(`<section class="two"><div><h2>How long a match takes</h2><div class="long"></div></div><div><h2>Where the time goes</h2><div class="spent"></div></div></section>`),
    el(`<section><h2>What a level is worth</h2><p>Your chance of winning the whole match, by your level and the best level among the others. Read across: the further ahead they are, the less your level is worth.</p><div class="wide worth"></div></section>`),
  ];

  // quantile of the match lengths
  const at = (m, q) => { let left = q * m.n; for (let r = 0; r < m.length.length; r++) { left -= m.length[r]; if (left <= 0) return r; } return 0; };

  function show(m) {
    const put = (sel, ...els) => out.querySelector(sel)?.replaceChildren(...els);
    const rounds = m.rounds / m.n, mid = at(m, 0.5), n = m.names.length;
    const tile = (label, value, note) => el(`<div class="tile"><span class="dim">${label}</span><b>${value}</b><span class="dim">${note}</span></div>`);
    const was = f => (before && before.n ? `, last run ${f(before)}` : '');
    put('.tiles',
      tile('A typical match', `${mid} rounds`, `most take ${at(m, 0.1)} to ${at(m, 0.9)}${was(b => at(b, 0.5))}`),
      tile('At 10 minutes a round', `${(mid / 6).toFixed(1)} hours`, 'better order food'),
      tile('Thrown back from J', `${(m.penalties / m.n).toFixed(1)} times`, `a match${was(b => (b.penalties / b.n).toFixed(1))}`),
      tile('Landlord teams win', pct(m.defended.reduce((a, b) => a + b, 0) / m.rounds), `of the rounds${was(b => pct(b.defended.reduce((x, y) => x + y, 0) / b.rounds))}`));
    const rows = m.names.map((name, i) => {
      const p = m.wins[i] / m.n, ci = 1.96 * Math.sqrt((p * (1 - p)) / m.n), c = people.find(x => name.startsWith(x.name));
      return { name, note: c.style, value: p, tip: `<b>${name}</b> won ${m.wins[i].toLocaleString('en')} of ${m.n.toLocaleString('en')} matches, ${pct(p)} ± ${(ci * 100).toFixed(1)}<br>landlord in ${pct(m.declared[i] / m.rounds)} of the rounds, defended ${pct(m.defended[i] / Math.max(1, m.declared[i]))} of them` };
    }).sort((a, b) => b.value - a.value);
    const luck = 1.96 * Math.sqrt((1 / n) * (1 - 1 / n) / m.n), exact = v => (100 * Math.max(0, v)).toFixed(1) + '%';
    put('.who', bars(rows, { label: 'Share of matches won by player', show: v => (v * 100).toFixed(1) + '%', mark: { at: 1 / n, text: `equal share ${(100 / n).toFixed(1)}%` } }),
      idea('Luck in a share', `Even if all ${n} were equally good, luck alone would spread their shares from about ${exact(1 / n - luck)} to ${exact(1 / n + luck)} after ${m.n.toLocaleString('en')} matches. Only a share outside of that says something about the player. Four times as many matches make the range half as wide.`));
    const wide = 4, last = Math.ceil(at(m, 0.99) / wide), bins = [...Array(last + 1).keys()].map(b => m.length.slice(b * wide, (b + 1) * wide).reduce((x, y) => x + y, 0) / m.n);
    const ghost = before && [...bins.keys()].map(b => before.length.slice(b * wide, (b + 1) * wide).reduce((x, y) => x + y, 0) / before.n);
    put('.long', columns(bins.map((v, b) => ({ name: b % 2 ? '' : b * wide, value: v, ghost: ghost?.[b], tip: `<b>${pct(v)}</b> of matches take ${b * wide} to ${b * wide + wide - 1} rounds${ghost ? `<br>last run ${pct(ghost[b])}` : ''}` })), { label: 'Match length in rounds', show: v => pct(v), mark: { at: (mid + 0.5) / wide, text: `typical: ${mid}` } }), legend(),
      ...(rounds > mid + 0.5 ? [idea('Mean and median', `Half of the matches are over after ${mid} rounds. That is the median. The average, or mean, is ${rounds.toFixed(1)}, because a few very long matches pull it up. When numbers are lopsided like this, the median tells you more about a typical match.`)] : []));
    put('.spent', columns(LEVELS.map(l => ({ name: rankName(l), strong: [10, 11, 14].includes(l), value: m.spent[l] / m.n / n, ghost: before ? before.spent[l] / before.n / before.names.length : undefined, tip: `At <b>${rankName(l)}</b> a player spends ${(m.spent[l] / m.n / n).toFixed(1)} rounds of a match${before ? `<br>last run ${(before.spent[l] / before.n / before.names.length).toFixed(1)}` : ''}` })), { label: 'Rounds a player spends at each level', show: v => v.toFixed(1) }), el('<div class="dim cap">Rounds a player spends at each level</div>'));
    put('.worth', heat(LEVELS.map(l => 'You at ' + rankName(l)), LEVELS.map(rankName), (i, k) => {
      const a = LEVELS[i], b = LEVELS[k], k0 = m.stood[a][b];
      return k0 < Math.max(40, m.n / 20) ? null : { value: m.won[a][b] / k0, tip: `You at <b>${rankName(a)}</b>, best other at <b>${rankName(b)}</b><br>${pct(m.won[a][b] / k0)} go on to win the match` };
    }, { show: v => Math.round(v * 100), top: 0.5 }), idea('Conditional probability', `At the start, somebody as good as the others wins 1 match in ${n}. Each cell here is the same chance once you know the levels, written P(you win | your level, their level). Read the bar as “given that”.`));
  }
  const legend = () => el(`<div class="dim cap">Rounds in a match${before ? '. <i class="key gold"></i> this run <i class="key ghost"></i> the run before' : ''}</div>`);

  // --- the race --------------------------------------------------------------

  async function run(rules, names) {
    try { race = await api('match?' + rules + '&seed=' + Math.floor(Math.random() * 1e6)); } catch (e) { toast(e.message); return; }
    if (!alive) return;
    const box = out.querySelector('.race');
    if (!box) return;
    const more = el('<button type="button">Another match</button>'), again = el('<button type="button">Replay</button>'), say = el('<span class="dim" aria-live="polite"></span>');
    const bar = el('<div class="line"></div>');
    bar.append(more, again, say);
    more.onclick = () => run(rules, names);
    again.onclick = () => animate(box, bar, say, names);
    animate(box, bar, say, names);
  }

  function animate(box, bar, say, names) {
    cancelAnimationFrame(frame);
    const m = race, rounds = m.levels.length - 1, n = names.length;
    const W = 640, H = 330, L = 30, R = 92, T = 10, B = 24;
    const x = r => L + (r / Math.max(1, rounds)) * (W - L - R), y = (l, p) => H - B - ((l - 3) / 11) * (H - T - B - 12) - 6 + (p - (n - 1) / 2) * 1.7;
    const g = document.createElementNS(NS, 'svg');
    const add = (tag, attrs, text) => { const e = document.createElementNS(NS, tag); for (const k in attrs) e.setAttribute(k, attrs[k]); if (text !== undefined) e.textContent = text; g.append(e); return e; };
    g.setAttribute('viewBox', `0 0 ${W} ${H}`); g.setAttribute('class', 'chart'); g.setAttribute('role', 'img');
    g.setAttribute('aria-label', `Levels by round. ${m.winner >= 0 ? names[m.winner] + ' won after ' + rounds + ' rounds' : 'Nobody won'}`);
    LEVELS.forEach(l => {
      const must = form.defend.checked && [10, 11, 14].includes(l), v = y(l, (n - 1) / 2);
      add('line', { x1: L, x2: W - R, y1: v, y2: v, stroke: must ? '#46534e' : '#1d2523' });
      add('text', { x: L - 8, y: v + 4, 'text-anchor': 'end', class: must ? 'axis strong' : 'axis' }, rankName(l));
    });
    for (let r = 0; r <= rounds; r += rounds > 40 ? 10 : 5) add('text', { x: x(r), y: H - 5, 'text-anchor': 'middle', class: 'axis' }, r || 'round');
    const lines = names.map((name, p) => add('path', { fill: 'none', stroke: INK.grey, 'stroke-width': 2, 'stroke-linejoin': 'round', 'stroke-linecap': 'round' }));
    const falls = document.createElementNS(NS, 'g'), heads = document.createElementNS(NS, 'g');
    g.append(falls, heads);
    box.replaceChildren(g, bar);
    say.textContent = '';
    const at = (p, t) => { const a = Math.floor(t), b = Math.min(rounds, a + 1), f = t - a; return y(m.levels[a][p] * (1 - f) + m.levels[b][p] * f, p); };
    const fallen = [];
    for (let r = 0; r < rounds; r++) for (let p = 0; p < n; p++) if (m.levels[r + 1][p] < m.levels[r][p]) fallen.push([r + 1, p]);
    const paint = (t, over) => {
      lines.forEach((e, p) => {
        let d = '';
        for (let r = 0; r <= Math.floor(t); r++) d += (r ? 'L' : 'M') + x(r).toFixed(1) + ' ' + y(m.levels[r][p], p).toFixed(1);
        e.setAttribute('d', d + 'L' + x(t).toFixed(1) + ' ' + at(p, t).toFixed(1));
        if (over) { e.setAttribute('stroke', p === m.winner ? INK.gold : '#4c5854'); e.setAttribute('stroke-width', p === m.winner ? 3 : 1.5); }
      });
      if (over && m.winner >= 0) g.insertBefore(lines[m.winner], falls);
      falls.replaceChildren(...fallen.filter(f => f[0] <= t).map(([r, p]) => {
        const c = document.createElementNS(NS, 'circle');
        for (const [k, v] of Object.entries({ cx: x(r), cy: y(m.levels[r][p], p), r: 4.5, fill: INK.red, stroke: INK.room, 'stroke-width': 2 })) c.setAttribute(k, v);
        hover(c, `Round ${r}: the landlord team lost at J, and <b>${names[p]}</b> fell from ${rankName(m.levels[r - 1][p])} to ${rankName(m.levels[r][p])}`);
        return c;
      }));
      const spots = {};
      names.forEach((name, p) => { const l = m.levels[Math.round(t)][p]; (spots[l] ??= []).push(p); });
      heads.replaceChildren(...Object.entries(spots).flatMap(([l, ps]) => {
        const v = ps.reduce((a, p) => a + at(p, t), 0) / ps.length;
        const e = document.createElementNS(NS, 'text');
        const text = ps.length > 2 ? names[ps.includes(m.winner) && over ? m.winner : ps[0]] + ' +' + (ps.length - 1) : ps.map(p => names[p]).join(', ');
        for (const [k, z] of Object.entries({ x: x(t) + 9, y: v + 4, class: over && ps.includes(m.winner) ? 'name' : 'axis' })) e.setAttribute(k, z);
        e.textContent = text;
        return [e];
      }));
    };
    // Each player's line tells where it stood in the round under the pointer.
    const hit = add('rect', { x: L, y: 0, width: W - L - R, height: H, fill: 'transparent' });
    hover(hit, e => {
      const b = g.getBoundingClientRect(), r = Math.max(0, Math.min(rounds, Math.round((((e.clientX - b.left) / b.width) * W - L) / (W - L - R) * rounds)));
      const order = names.map((name, p) => [name, m.levels[r][p]]).sort((a, c) => c[1] - a[1]);
      return `<b>${r ? 'After round ' + r : 'At the start'}</b>${r ? `<br>${names[m.landlord[r - 1]]} was landlord and ${m.defended[r - 1] ? 'held' : 'lost'}` : ''}<br>${order.map(o => `${o[0]} ${rankName(o[1])}`).join(' · ')}`;
    });
    g.insertBefore(hit, falls);
    const still = matchMedia('(prefers-reduced-motion: reduce)').matches, length = still ? 1 : Math.min(9000, 1200 + rounds * 170), t0 = performance.now();
    const tick = now => {
      if (!alive) return;
      const k = Math.max(0, Math.min(1, (now - t0) / length)), over = k >= 1; // a frame can be stamped before t0
      paint(k * rounds, over);
      if (over) say.innerHTML = m.winner >= 0 ? `<b>${names[m.winner]}</b> wins after ${rounds} rounds.${fallen.length ? ` <i class="key red"></i> ${fallen.length} fell back from a loss at J.` : ''}` : 'Nobody won before the round limit.';
      else frame = requestAnimationFrame(tick);
    };
    frame = requestAnimationFrame(tick);
  }

  api('characters').then(c => {
    if (!alive) return;
    people = c;
    who = c.slice(0, 7).map(x => x.name);
    draw();
    form.requestSubmit();
  }).catch(e => toast(e.message));
  return () => { alive = false; cancelAnimationFrame(frame); hideTip(); if (src) src.close(); };
}
