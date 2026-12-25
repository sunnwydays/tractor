import { card, cardName, el, place, toast, TRUMP } from './table.js';
import { columns, hideTip } from './charts.js';

// Learn shows a lesson step by step: the table, one sentence, and whatever the
// reader asks for. It knows cards but no game. All it says is in data/learn.json,
// written by internal/tutor, so it works without the server.
export function learn(root, query) {
  let alive = true, book, lesson, names, steps = [], at = 0, timer = null;
  let all = false, why = false, odds = load('odds', false);
  let fresh = false, turned = null; // what to animate in the next draw: the last play, one hand or 'all'
  const parts = []; // { name, from }
  const open = new Set(); // seats whose cards lie face up
  const met = new Set(); // rules that have been on the page
  const guesses = {}; // step -> answer picked
  const page = el(`<div class="play learn">
    <section class="stage"><div class="felt"></div><div class="status"></div>
      <div class="tell"><div class="parts"><b></b><div class="track"></div></div><p class="line" aria-live="polite"></p></div>
      <div class="bar"><span class="go"><button class="back" title="Left arrow key">Back</button><button class="main next" title="Right arrow key">Next</button><button class="ask" aria-pressed="false">Why?</button></span>
        <span class="more"><button class="run">Run</button><select aria-label="Speed"><option value=".6">Slow</option><option value="1" selected>Normal</option><option value="2">Fast</option></select><button class="skip"></button><button class="all" aria-pressed="false">Show all hands</button></span></div>
      <div class="fans"></div></section>
    <aside class="side"></aside></div>`);
  const $ = s => page.querySelector(s);
  const felt = $('.felt'), side = $('.side');

  // --- moving through the steps --------------------------------------------------

  const part = i => parts.findLastIndex(p => p.from <= i);
  const asks = i => odds && steps[i].odds && guesses[i] === undefined;

  function go(i, running) {
    i = Math.max(0, Math.min(steps.length - 1, i));
    if (i === at) return stop();
    if (!running) stop();
    fresh = i === at + 1;
    at = i;
    // Running stops for whatever is new, so that there is time to read it.
    if (running && (asks(at) || (steps[at].new && !met.has(steps[at].rule)))) stop('Go on');
    if (at === steps.length - 1) stop();
    draw();
    history.replaceState(null, '', `#learn?step=${at + 1}`);
    if (timer) tick();
  }

  function stop(label = 'Run') {
    clearTimeout(timer);
    timer = null;
    $('.run').textContent = label;
  }

  function tick() { // waits as long as it takes to read what is there
    const s = steps[at], y = why && s.why ? [...s.why.because, ...(s.why.knew ?? []), s.why.instead?.say ?? ''] : [];
    clearTimeout(timer);
    timer = setTimeout(() => go(at + 1, true), (900 + 48 * [s.say, ...y].join('').length) / $('select').value);
  }

  $('.next').onclick = () => (at === steps.length - 1 ? go(0) : go(at + 1));
  $('.back').onclick = () => go(at - 1);
  $('.skip').onclick = () => go(parts[part(at) + 1].from);
  $('.run').onclick = () => {
    if (timer) return stop();
    if (at === steps.length - 1) go(0);
    tick();
    $('.run').textContent = 'Pause';
  };
  $('.ask').onclick = () => {
    why = !why;
    stop();
    draw();
    side.querySelector('.why')?.scrollIntoView({ block: 'nearest', behavior: 'smooth' }); // on a phone it is further down
  };
  $('.all').onclick = () => {
    all = !all;
    open.clear();
    if (all) names.forEach((_, p) => open.add(p));
    turned = 'all';
    draw();
  };
  function onKey(e) {
    if (!steps.length || e.target.closest('select') || e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === 'ArrowRight') go(e.shiftKey ? parts[part(at) + 1]?.from ?? steps.length - 1 : at + 1);
    else if (e.key === 'ArrowLeft') go(e.shiftKey ? parts[Math.max(0, part(at) - (parts[part(at)].from === at ? 1 : 0))].from : at - 1);
    else return;
    e.preventDefault();
  }

  // --- the table ---------------------------------------------------------------------

  // hand is what a seat holds: before a move, with the cards of the move raised.
  function hand(p) {
    const s = steps[at], now = s.hands[p] ?? [], size = h => h.reduce((n, g) => n + g.length, 0);
    if (s.seat !== p || !s.used) return { groups: now, up: [] };
    const before = steps[at - 1]?.hands[p] ?? [];
    return size(before) > size(now) ? { groups: before, up: s.used, may: s.may } : { groups: now, up: s.used };
  }

  function fan(p, st) {
    let room = 0.58; // the width of the fan, in cards
    const h = hand(p), up = [...h.up], shown = open.has(p), e = el(`<div class="fan ${shown ? 'face' : ''} ${turned === p || turned === 'all' ? 'turned' : ''}"></div>`);
    h.groups.forEach((g, k) => g.forEach((c, i) => {
      if (!shown) return e.append(el('<i class="rear"></i>'));
      const x = card(c, st);
      x.title = cardName(c);
      if (k && !i) x.classList.add('gap');
      if (g[i + 1] === c) x.classList.add('twin');
      room += g[i - 1] === c ? 0.16 : k && !i ? 0.6 : 0.42;
      const j = up.indexOf(c);
      if (j >= 0) { up.splice(j, 1); x.classList.add('up'); } else if (h.may && !h.may.includes(c)) x.classList.add('no');
      e.append(x);
    }));
    e.style.setProperty('--room', room.toFixed(2));
    return e;
  }

  // marks gives cards their gold edge.
  const marks = s => ({ group: Object.fromEntries(s.marked.map(c => [c, TRUMP])) });

  function drawTable(s) {
    const n = names.length, st = marks(s);
    const way = p => place(p, n, 1, 1).map(v => (v - 50).toFixed(3)); // from the middle, the distances are in the stylesheet
    felt.replaceChildren(middle(s, st));
    $('.status').replaceChildren(middle(s, st));
    $('.fans').replaceChildren();
    names.forEach((name, p) => {
      const [x, y] = way(p), b = s.badges[p], held = (s.hands[p] ?? []).flat().length;
      const pod = el(`<button class="pod ${s.seat === p ? 'turn' : ''}" aria-pressed="${open.has(p)}" title="${open.has(p) ? `Turn ${name}'s cards face down` : `Look at ${name}'s cards`}">
        <span class="who">${name}${b ? `<span class="badge ${b.color === 'red' ? 'friend' : ''}" title="${b.name}">${b.mark}<span> ${b.name}</span></span>` : ''}</span>
        <span class="sub num">${held ? `<span>${held} card${held > 1 ? 's' : ''}</span>` : ''}${s.notes[p] ? `<span>${s.notes[p]}</span>` : ''}</span></button>`);
      const seat = el(`<div class="seat ${x < -0.5 ? 'west' : x > 0.5 ? 'east' : ''}" style="--x:${x};--y:${y}"></div>`);
      seat.append(pod, fan(p, st));
      seat.onclick = e => {
        if (!held) return;
        open.has(p) ? open.delete(p) : open.add(p);
        all = open.size === n;
        turned = p;
        draw();
        if (!e.detail) felt.querySelectorAll('.pod')[p].focus(); // it was the keyboard
      };
      felt.append(seat);
      if (open.has(p) && held) {
        const line = el(`<div class="line"><b>${name}</b></div>`);
        line.append(fan(p, st));
        $('.fans').append(line);
      }
    });
    s.trick.forEach((l, i) => {
      const [x, y] = way(l.seat);
      const e = el(`<div class="spot ${l.seat === s.best ? 'best' : ''} ${l.cards.length > 3 ? 'many' : ''} ${fresh && s.used && i === s.trick.length - 1 ? 'fresh' : ''}" style="--x:${x};--y:${y};z-index:${Math.round(9 + 5 * y)}"><div class="row"></div></div>`);
      l.cards.forEach(c => e.firstChild.append(card(c, st)));
      if (l.tag) e.append(el(`<span class="tag">${l.tag}</span>`));
      felt.append(e);
    });
  }

  function middle(s, st) {
    const m = s.middle, e = el(`<div class="mid ${m.meter ? 'on' : ''}"></div>`);
    if (m.big) e.append(el(`<div class="big">${rich(m.big)}</div>`));
    (m.lines ?? []).forEach(t => e.append(el(`<div class="calls num">${rich(t)}</div>`)));
    if (m.meter) e.append(el(`<div class="goal"><div class="calls num">${m.meter.name} <b>${m.meter.at}</b> of ${m.meter.of}</div><div class="meter"><i style="width:${Math.min(100, (100 * m.meter.at) / m.meter.of)}%"></i></div></div>`));
    if (s.pile.cards) {
      const r = el('<div class="row bare"></div>');
      s.pile.cards.forEach(c => { const x = card(c, st); if (s.pile.faint?.includes(c)) x.classList.add('no'); r.append(x); });
      e.append(r);
    } else if (s.pile.n) {
      const layers = Math.min(7, 2 + Math.floor(s.pile.n / 20));
      e.append(el(`<div class="pile ${m.big ? 'small' : ''}"><span>${'<i class="rear"></i>'.repeat(layers)}</span><div class="calls num">${s.pile.n} ${s.pile.name}</div></div>`));
    }
    return e;
  }

  // --- the words -------------------------------------------------------------------------

  // rich shows cards within a sentence as small cards.
  const rich = t => t.replace(/[&<>]/g, c => `&#${c.charCodeAt(0)};`).replaceAll("'", '’').replace(/(10|[2-9JQKA])?([♠♥♣♦])/g, (_, r, s) => {
    const red = '♥♦'.includes(s);
    return r ? `<span class="chit ${red ? 'red' : ''}">${r}${s}</span>` : red ? `<span class="sred">${s}</span>` : s;
  });
  const para = (t, cls = '') => el(`<p class="${cls}">${rich(t)}</p>`);
  const lower = t => t[0].toLowerCase() + t.slice(1);

  function drawWhy(s) {
    const e = el(`<section class="why"><h3><span>${s.why ? `Why did ${names[s.seat]} do that?` : 'Why?'}</span><button>Hide</button></h3></section>`);
    e.querySelector('button').onclick = () => $('.ask').click();
    if (!s.why) { e.append(para('Nobody had to decide anything here.', 'dim')); return e; }
    s.why.because.forEach(t => e.append(para(t)));
    if (s.why.knew) { e.append(el(`<h4>What ${names[s.seat]} knew</h4>`)); s.why.knew.forEach(t => e.append(para(t))); }
    if (s.why.instead) {
      e.append(el('<h4>What else was possible</h4>'));
      const r = el('<div class="row bare"></div>');
      (s.why.instead.cards ?? []).forEach(c => r.append(card(c, marks(s))));
      if (r.firstChild) e.append(r);
      e.append(para(s.why.instead.say));
    }
    return e;
  }

  function drawRule(s) {
    const r = book.rules.find(x => x.id === s.rule);
    return el(`<section class="leaf rule ${s.new ? 'new' : ''} ${s.new && fresh ? 'fresh' : ''}"><h3>${r.name}${r.term ? ` <small>${r.term}</small>` : ''}${s.new ? '<span class="badge friend">New</span>' : ''}</h3><p>${rich(r.text)}</p></section>`);
  }

  function drawOdds(s) {
    const e = el(`<section class="odds"><h3>The odds <button aria-pressed="${odds}">${odds ? 'On' : 'Off'}</button></h3></section>`);
    e.querySelector('button').onclick = () => { odds = !odds; save('odds', odds); draw(); side.querySelector('.odds button').focus(); };
    const asked = steps.map((x, i) => (x.odds ? i : -1)).filter(i => i >= 0);
    if (!odds) { e.append(para(`${asked.length} short questions about chances and strategy, answered with the cards on this table.`, 'dim')); return e; }
    const row = el('<div class="dots"></div>');
    asked.forEach(i => {
      const o = steps[i].odds, g = guesses[i], idea = book.ideas.find(x => x.id === o.idea).name;
      const b = el(`<button class="${g === undefined ? '' : g === o.right ? 'right' : 'wrong'} ${i === at ? 'on' : ''}" title="${idea}" aria-label="${idea}, ${parts[part(i)].name}"></button>`);
      b.onclick = () => go(i);
      row.append(b);
    });
    e.append(row);
    const o = s.odds;
    if (!o) {
      const next = asked.find(i => i > at && guesses[i] === undefined) ?? asked.find(i => guesses[i] === undefined);
      if (next === undefined) e.append(para('You have answered all of them.', 'dim'));
      else {
        const b = el(`<button>Next question: ${lower(parts[part(next)].name)}</button>`);
        b.onclick = () => go(next);
        e.append(b);
      }
      return e;
    }
    e.append(para(o.ask, 'q'));
    const picked = guesses[at];
    const list = el('<div class="picks"></div>');
    o.picks.forEach((t, i) => {
      const b = el(`<button class="${picked === undefined ? '' : i === o.right ? 'right' : i === picked ? 'wrong' : ''}" ${picked === undefined ? '' : 'disabled'}>${rich(t)}</button>`);
      b.onclick = () => { guesses[at] = i; draw(); };
      list.append(b);
    });
    e.append(list);
    if (picked === undefined) return e;
    const work = el('<ol></ol>');
    o.work.forEach(t => work.append(el(`<li>${rich(t)}</li>`)));
    e.append(work);
    if (o.chart) {
      e.append(el(`<h4>${o.chart.name}</h4>`));
      e.append(columns(o.chart.cols.map(c => ({ name: c.name, value: c.share, tip: `${c.label}: <b>${(100 * c.share).toFixed(1)}%</b> of rounds` })), { width: 380, show: v => Math.round(100 * v) + '%', label: o.chart.name, mark: { at: o.chart.at, text: o.chart.mark } }));
    }
    const idea = book.ideas.find(x => x.id === o.idea);
    e.append(el(`<div class="idea"><b>${idea.name}</b> ${rich(idea.text)}</div>`));
    return e;
  }

  // --- all of it ---------------------------------------------------------------------------

  function draw() {
    const s = steps[at], k = part(at);
    hideTip();
    drawTable(s);
    $('.parts b').textContent = parts[k].name;
    page.querySelectorAll('.track i').forEach((bar, i) => {
      const from = parts[i].from, to = parts[i + 1]?.from ?? steps.length;
      bar.style.width = `${100 * Math.max(0, Math.min(1, (at + 1 - from) / (to - from)))}%`;
    });
    $('p.line').innerHTML = rich(s.say);
    $('.back').disabled = at === 0;
    $('.next').textContent = at === steps.length - 1 ? 'Start again' : 'Next';
    $('.skip').hidden = k === parts.length - 1;
    if (parts[k + 1]) $('.skip').innerHTML = `<span>Skip to </span>${lower(parts[k + 1].name)}`;
    $('.ask').disabled = !s.why && !why;
    $('.ask').setAttribute('aria-pressed', why);
    $('.all').innerHTML = `<span>${all ? 'Hide' : 'Show'} </span>all hands`;
    $('.all').setAttribute('aria-pressed', all);
    side.replaceChildren();
    if (why) side.append(drawWhy(s));
    if (at === 0) side.append(el(`<section><h3>${lesson.title}</h3><p>${rich(lesson.about)}</p><p>Click your way through it or let it run. Click a player to look at their cards. And whenever a move puzzles you, ask why.</p></section>`));
    side.append(drawRule(s));
    if (at === steps.length - 1) (lesson.more ?? []).forEach(l => side.append(el(`<a class="onward" href="${l.to}">${l.text}</a>`)));
    side.append(drawOdds(s));
    met.add(s.rule);
    fresh = false;
    turned = null;
  }

  // Of the table, the file has only what changes from one step to the next.
  function whole(l) {
    let t = { hands: {} };
    return l.steps.map(s => {
      const now = { ...t, hands: { ...t.hands, ...s.hands } };
      for (const k of ['trick', 'best', 'pile', 'badges', 'notes', 'middle', 'marked']) if (k in s) now[k] = s[k];
      t = now;
      return { ...s, ...now };
    });
  }

  fetch('data/learn.json').then(r => r.json()).then(b => {
    if (!alive) return;
    book = b;
    lesson = b.lessons[0];
    names = lesson.names;
    steps = whole(lesson);
    steps.forEach((s, i) => { if (s.part) parts.push({ name: s.part, from: i }); });
    parts.forEach(p => { const x = el(`<button title="${p.name}" aria-label="${p.name}"><i></i></button>`); x.onclick = () => go(p.from); $('.track').append(x); });
    at = Math.max(0, Math.min(steps.length - 1, (+query.get('step') || 1) - 1));
    root.append(page);
    draw();
  }).catch(e => toast(e.message));
  addEventListener('keydown', onKey);
  return () => { alive = false; stop(); hideTip(); removeEventListener('keydown', onKey); };
}

const save = (k, v) => localStorage.setItem('ff.learn.' + k, JSON.stringify(v));
function load(k, d) { try { return JSON.parse(localStorage.getItem('ff.learn.' + k)) ?? d; } catch { return d; } }
