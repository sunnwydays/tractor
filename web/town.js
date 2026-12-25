import { api, el, pct, report, signed, toast } from './table.js';
import { areas, bar, hideTip, hover, INK, lean, lines, WHO } from './charts.js';
import { idea } from './odds.js';

const PEOPLE = 200, COLS = 20, DAYS = 60;
const NS = 'http://www.w3.org/2000/svg';

// Town is a population that plays all day and copies whoever does well.
export function town(root) {
  let src = null, alive = true, styles = [], share = [], score = [], days = [], moved = [], crowd = [];
  const banned = new Set();
  const page = el(`<div class="doc wider town"><h1>Town</h1>
    <p>${PEOPLE} people play Finding Friends all day, each with a style of their own. In the evening, those who did badly copy somebody who did better. Which style takes over, and can anybody else get in after that?</p>
    <div class="cols"><label>The town starts out as <select name="first"></select></label><label>Players at a table <select name="players"><option>7</option><option>8</option><option>9</option></select></label>
      <button class="main go">Run</button><button class="again">Start over</button><span class="dim num day" aria-live="polite"></span></div>
    <div class="split"><div class="crowd"></div><div class="styles"></div></div>
    <p class="verdict"></p>
    <div class="past"></div><div class="doors"></div></div>`);
  root.append(page);
  const $ = q => page.querySelector(q);
  $('.verdict').after(idea('Everything is relative', 'The levels up there are measured against the average of the town. So the leader’s edge shrinks as more and more people copy it: once nearly everybody plays that way, the leader is the average.'));
  const first = $('[name=first]'), players = $('[name=players]'), go = $('.go');
  const full = s => `${s.name} ${s.style}`;
  const color = i => WHO[styles[i].name];

  // --- the crowd ---------------------------------------------------------------

  function drawCrowd() {
    const g = document.createElementNS(NS, 'svg');
    g.setAttribute('viewBox', `0 0 ${COLS * 30} ${(PEOPLE / COLS) * 30}`);
    g.setAttribute('role', 'img');
    g.setAttribute('aria-label', 'The people of the town, coloured by style');
    crowd.forEach((p, i) => {
      p.e = document.createElementNS(NS, 'g');
      p.e.setAttribute('transform', `translate(${(i % COLS) * 30 + 15} ${Math.floor(i / COLS) * 30 + 15})`);
      p.e.innerHTML = '<g class="who"><circle r="12"/><text y="4.5" text-anchor="middle"></text></g>';
      hover(p.e, () => full(styles[p.style]));
      dress(p);
      g.append(p.e);
    });
    $('.crowd').replaceChildren(g);
  }
  function dress(p) {
    p.e.querySelector('circle').setAttribute('fill', color(p.style));
    p.e.querySelector('text').textContent = styles[p.style].name[0];
  }

  // heads rounds the shares to people.
  function heads() {
    const want = share.map(x => x * PEOPLE), n = want.map(Math.floor);
    want.map((x, i) => [x - n[i], i]).sort((a, b) => b[0] - a[0]).slice(0, PEOPLE - n.reduce((a, b) => a + b, 0)).forEach(([, i]) => n[i]++);
    return n;
  }

  // settle lets as few people as possible change their style to fit the shares.
  function settle() {
    const want = heads(), have = want.map(() => 0), free = [];
    crowd.forEach(p => have[p.style]++);
    const order = crowd.map(p => [Math.random(), p]).sort((a, b) => a[0] - b[0]).map(x => x[1]);
    order.forEach(p => { if (have[p.style] > want[p.style]) { have[p.style]--; free.push(p); } });
    want.forEach((n, i) => {
      for (; have[i] < n; have[i]++) {
        const p = free.pop();
        p.style = i;
        dress(p);
        p.e.firstElementChild.animate?.([{ transform: 'scale(1.5)' }, { transform: 'scale(1)' }], { duration: 450, easing: 'ease-out' });
      }
    });
  }

  // --- the styles -----------------------------------------------------------------

  function drawStyles() {
    const t = el('<table><thead><tr><th></th><th>Style</th><th class="r">People</th><th>Levels a round, against the town</th><th></th></tr></thead><tbody></tbody></table>');
    const n = heads(), top = Math.max(0.2, ...score.map(x => Math.abs(x ?? 0)));
    styles.forEach((s, i) => {
      const tr = el(`<tr class="${n[i] ? '' : 'gone'}"><td><i class="chip" style="background:${color(i)}">${s.name[0]}</i></td><td><b>${s.name}</b> ${s.style}</td><td class="r num">${n[i]}</td><td class="b"></td><td class="r"><button class="in">+10 people</button> <button class="out">${banned.has(i) ? 'Let back in' : 'Ban'}</button></td></tr>`);
      if (score[i] !== undefined) tr.querySelector('.b').append(bar(score[i], top, `${full(s)} scores ${signed(score[i])} levels a round against the town's average${n[i] ? '' : ', or would if somebody tried it'}`));
      hover(tr.children[1], `<b>${full(s)}</b><br>${s.about}`);
      tr.querySelector('.in').onclick = () => visit(i);
      tr.querySelector('.in').disabled = banned.has(i);
      tr.querySelector('.out').onclick = () => ban(i);
      tr.querySelector('.out').disabled = !banned.has(i) && banned.size === styles.length - 2;
      t.lastElementChild.append(tr);
    });
    $('.styles').replaceChildren(t);
  }

  function drawVerdict() {
    const v = $('.verdict');
    if (days.length < 3) { v.innerHTML = '<span class="dim">Give it a few days.</span>'; return; }
    const lead = share.indexOf(Math.max(...share)), others = score.map((x, i) => [x ?? -9, i]).filter(([, i]) => i !== lead).sort((a, b) => b[0] - a[0]);
    const [best, who] = others[0], name = i => `<b>${full(styles[i])}</b>`;
    if (share[lead] > 0.85) {
      v.innerHTML = best < 0.03 ? `${name(lead)} has taken over. Anybody who tries something else here does worse, so nothing changes any more.`
        : `Nearly everybody plays like ${name(lead)}, but ${name(who)} would score ${signed(best)} here. That won't last.`;
    } else {
      const up = share[lead] && others[0][0] > (score[lead] ?? -9) ? who : lead;
      v.innerHTML = score[up] > 0.03 ? `${name(up)} is doing best at the moment, ${signed(score[up])} levels a round above the average.` : 'No style has a clear edge in this company.';
    }
  }

  function drawPast() {
    const box = $('.past');
    if (days.length < 2) { box.replaceChildren(); return; }
    const count = Math.max(20, days.length + 1);
    const tick = Math.ceil(count / 14), ticks = [...Array(count).keys()].filter(i => i % tick === 0).map(i => ({ at: i, text: i + 1 }));
    const all = days.map(d => d.share).concat([share]);
    let soft = days[0].landlord;
    const win = days.map((d, i) => ({ at: i, v: (soft = i ? soft * 0.7 + d.landlord * 0.3 : soft) }));
    box.replaceChildren(el('<h2>Who lived here, day by day</h2>'),
      areas(all, styles.map((s, i) => ({ name: s.name, color: color(i) })), { count, ticks, marks: moved, label: 'Share of the town by style and day',
        tip: i => `<b>Day ${i + 1}</b><br>${all[i].map((x, k) => [x, k]).filter(x => x[0] >= 0.005).sort((a, b) => b[0] - a[0]).map(([x, k]) => `<i class="chip" style="background:${color(k)}"></i> ${styles[k].name} ${pct(x)}`).join('<br>')}` }),
      el('<h2>What that does to the game</h2>'), el('<p class="dim">How often the landlord team wins. Who the players are changes how fair the rules are.</p>'),
      lines([{ points: win, color: INK.gold, end: pct(win.at(-1).v) }], { count, ticks, height: 150, right: 96, low: 0.3, high: 0.7, label: 'Landlord team wins, by day', tip: i => `Day ${i + 1}: the landlord team wins <b>${pct(win[i].v)}</b>, the peasants make ${Math.round(days[i].points)} points` }));
  }

  // --- who gets in where ------------------------------------------------------------

  // drawDoors is the table behind it all, measured beforehand: rows are towns where
  // everybody plays alike, columns are newcomers.
  function drawDoors(f) {
    const mean = k => f.gain.reduce((a, row) => a + row[k].mean, 0), order = [...f.who.keys()].sort((a, b) => mean(b) - mean(a));
    const about = k => styles.find(s => s.name === f.who[k]), top = Math.max(...f.gain.flat().map(g => Math.abs(g.mean)));
    const shut = order.filter(t => f.gain[t].every((g, k) => k === t || g.mean <= g.ci)), always = order.filter(k => f.gain.every((row, t) => t === k || row[k].mean > row[k].ci));
    const t = el(`<table class="heat doors"><thead><tr><th>Everybody plays like</th>${order.map(k => `<th>${f.who[k]}</th>`).join('')}<th>Landlord wins</th></tr></thead><tbody></tbody></table>`);
    order.forEach(a => {
      const tr = el(`<tr><th><i class="chip" style="background:${WHO[f.who[a]]}">${f.who[a][0]}</i> ${full(about(a))}</th></tr>`);
      order.forEach(b => {
        const g = f.gain[a][b];
        if (a === b) { tr.append(el('<td class="own"></td>')); return; }
        const td = el(`<td style="${lean(g.mean / top)}"><a href="#lab?${new URLSearchParams({ scope: 'seat', field: about(a).spec, base: about(a).spec, variant: about(b).spec })}">${signed(g.mean)}</a></td>`);
        hover(td, `${full(about(b))} among six like ${full(about(a))}:<br><b>${signed(g.mean)} ± ${g.ci.toFixed(2)}</b> levels a round against playing along<br>Click to measure it again`);
        tr.append(td);
      });
      tr.append(el(`<td class="plain">${pct(f.landlord[a])}</td>`));
      t.lastElementChild.append(tr);
    });
    const names = ks => ks.map(k => full(about(k))).join(', ');
    const wide = el('<div class="wide"></div>');
    wide.append(t);
    $('.doors').replaceChildren(el('<h2>Who gets in where</h2>'), el('<p>One newcomer sits down with six people who all play the same style. Each number is what they gain by playing their own style instead of joining in, in levels a round. A row without gold is a town nobody can break into.</p>'), wide,
      el(`<p class="verdict">${always.length ? `<b>${names(always)}</b> gets in everywhere. ` : ''}${shut.length === 1 ? `Only the town of <b>${names(shut)}</b> keeps everybody else out.` : shut.length ? `These towns keep everybody out: <b>${names(shut)}</b>.` : 'No town keeps everybody else out.'}</p>`),
      idea('Nash equilibrium', 'That is what game theory calls a town that keeps everybody out: nobody gains by being the only one to change. It doesn’t have to be a good town, only a stable one. At a table like that, the best you can do is play along.'));
  }

  // --- time -------------------------------------------------------------------------

  function show() {
    settle(); drawStyles(); drawVerdict(); drawPast();
    $('.day').textContent = days.length ? `Day ${days.length}` : '';
  }

  function stop() { if (src) src.close(); src = null; go.textContent = days.length ? 'Go on' : 'Run'; }

  function run() {
    stop();
    const here = styles.map((_, i) => i).filter(i => !banned.has(i));
    const q = new URLSearchParams({ who: here.map(i => styles[i].name), share: here.map(i => (share[i] * 100).toFixed(4)), players: players.value, days: DAYS, seed: 900000000 + Math.floor(Math.random() * 1e6) * 1000 });
    const mine = src = new EventSource('/api/town?' + q);
    go.textContent = 'Pause';
    src.onmessage = m => {
      const d = JSON.parse(m.data);
      if (!alive || src !== mine) return;
      if (d.error) { toast(d.error); stop(); return; }
      const all = xs => styles.map((_, i) => (banned.has(i) ? 0 : xs[here.indexOf(i)]));
      score = styles.map((_, i) => { const x = d.score[here.indexOf(i)]; return x === undefined || score[i] === undefined ? x : score[i] * 0.65 + x * 0.35; });
      days.push({ share: all(d.share), landlord: d.landlord, points: d.points });
      share = all(d.next);
      show();
      if (d.over) stop();
    };
    src.onerror = () => { if (src === mine) { toast('The town went quiet. Is the server still running?'); stop(); } };
  }

  // visit lets ten people of a style move in.
  function visit(i) {
    const was = !!src;
    share = share.map(x => x * (1 - 10 / PEOPLE));
    share[i] += 10 / PEOPLE;
    if (days.length) moved.push({ at: days.length, text: `+${styles[i].name}` });
    if (was || days.length) run();
    show();
  }

  // ban sends the people of a style away, or allows them again.
  function ban(i) {
    const was = !!src;
    if (banned.delete(i)) share[i] = 0;
    else {
      banned.add(i);
      const rest = 1 - share[i];
      share = share.map((x, k) => (k === i ? 0 : rest > 0.001 ? x / rest : banned.has(k) ? 0 : 1 / (styles.length - banned.size)));
      score[i] = undefined;
    }
    if (days.length) moved.push({ at: days.length, text: `${banned.has(i) ? '−' : ''}${styles[i].name}` });
    if (was) run();
    show();
  }

  function reset() {
    stop();
    let one = styles.findIndex(s => s.name === first.value);
    if (banned.has(one)) banned.delete(one);
    share = styles.map((_, i) => (banned.has(i) || i === one ? 0 : 0.01));
    share[one] = 1 - share.reduce((a, b) => a + b, 0);
    score = []; days = []; moved = [];
    const n = heads();
    crowd = n.flatMap((k, i) => Array(k).fill(i)).map(x => [Math.random(), x]).sort((a, b) => a[0] - b[0]).map(x => ({ style: x[1] }));
    drawCrowd(); show();
    go.textContent = 'Run';
  }

  go.onclick = () => (src ? stop() : run());
  $('.again').onclick = reset;
  first.onchange = reset;
  players.onchange = reset;
  api('characters').then(list => {
    if (!alive) return;
    styles = Object.keys(WHO).map(n => list.find(c => c.name === n));
    first.append(...styles.map(s => el(`<option value="${s.name}">${full(s)}</option>`)));
    first.value = 'Mei';
    reset();
    return report().then(r => { if (alive && r.fields) drawDoors(r.fields); });
  }).catch(e => toast(e.message));
  return () => { alive = false; hideTip(); if (src) src.close(); };
}
