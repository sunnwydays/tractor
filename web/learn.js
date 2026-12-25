import { card, cardName, el, place, toast, TRUMP } from './table.js';
import { columns, hideTip } from './charts.js';
import { idea, oddsOn, setOdds } from './odds.js';
import { book, contents, link, lookup, para, progress, reached, rear, rich } from './book.js';

// Learn shows the list of lessons, or one of them step by step: the table, one
// sentence, and whatever the reader asks for. It knows cards but no game. All it
// says is in data/learn.json, written by internal/tutor, so it works without the server.
export function learn(root, query) {
  let leave = () => {}, alive = true;
  book().then(b => {
    if (!alive) return;
    const k = b.lessons.findIndex(l => l.id === query.get('lesson'));
    leave = k < 0 ? contents(root, b) : play(root, b, k, +query.get('step') || 1);
  }).catch(e => toast(e.message));
  return () => { alive = false; leave(); };
}

function play(root, book, k, from) {
  const lesson = book.lessons[k], after = book.lessons[k + 1], names = lesson.names, steps = whole(lesson);
  const parts = steps.flatMap((s, i) => (s.part ? [{ name: s.part, from: i }] : [])), asked = steps.flatMap((s, i) => (s.odds ? [i] : []));
  let at = Math.max(0, Math.min(steps.length - 1, from - 1)), timer = null;
  let why = false, look = null; // what the reader has opened
  let fresh = false; // whether the last play is new on the table
  let faces = new Set(); // seats whose cards lay face up in the last draw
  const own = new Map(); // seat -> whether the reader wants its cards face up
  const met = new Set(); // rules that have been on the page, or in a lesson that is done
  const answers = {}, guesses = {}; // step -> answer picked, to the lesson's questions and to those about the odds
  const { done } = progress();
  done.forEach(id => book.lessons.find(l => l.id === id)?.steps.forEach(s => met.add(s.rule)));
  const page = el(`<div class="play learn">
    <section class="stage"><div class="head"><a href="#learn">‹ All lessons</a><b>${lesson.title}</b></div>
      <div class="felt"></div><div class="status"></div>
      <div class="tell ${steps.some(s => s.ask) ? 'asks' : ''}"><div class="parts"><b></b><div class="track"></div></div><p class="line" aria-live="polite"></p><div class="quiz"></div></div>
      <div class="bar"><span class="go"><button class="back" title="Left arrow key">Back</button><button class="main next" title="Right arrow key"></button><button class="ask" aria-pressed="false">Why?</button><button class="rules" aria-pressed="false" title="Look up a rule or a word">Rules</button></span>
        <span class="more"><button class="run">Run</button><select aria-label="Speed"><option value=".6">Slow</option><option value="1" selected>Normal</option><option value="2">Fast</option></select><button class="skip"></button><button class="all" aria-pressed="false"></button></span></div>
      <div class="fans"></div></section>
    <aside class="side"></aside></div>`);
  const $ = s => page.querySelector(s);
  const felt = $('.felt'), side = $('.side');

  // --- moving through the steps --------------------------------------------------

  const part = i => parts.findLastIndex(p => p.from <= i), last = () => at === steps.length - 1;
  const waits = i => (steps[i].ask && answers[i] === undefined) || (oddsOn() && steps[i].odds && guesses[i] === undefined);

  function go(i, running) {
    i = Math.max(0, Math.min(steps.length - 1, i));
    if (i === at) return stop();
    if (!running) stop();
    fresh = i === at + 1;
    at = i;
    own.forEach((yes, p) => yes || own.delete(p)); // turned down is only for a hand that a step turns up
    // Running stops for whatever is new and for questions, so that there is time to think.
    if (running && (waits(at) || (steps[at].new && !met.has(steps[at].rule)))) stop('Go on');
    if (last()) stop();
    draw();
    history.replaceState(null, '', link(lesson, at + 1));
    if (timer) tick();
  }

  function stop(label = 'Run') {
    clearTimeout(timer);
    timer = null;
    $('.run').textContent = label;
  }

  function tick() { // waits as long as it takes to read what is there
    const s = steps[at], y = why && s.why ? [...s.why.because, ...(s.why.knew ?? []), s.why.instead?.say ?? ''] : [];
    const more = [s.ask?.say ?? '', ...(s.middle.rows ?? []).map(r => r.name + (r.text ?? ''))];
    clearTimeout(timer);
    timer = setTimeout(() => go(at + 1, true), (900 + 48 * [s.say, ...y, ...more].join('').length) / $('select').value);
  }

  $('.next').onclick = () => { if (last()) location.hash = after ? link(after) : '#learn'; else go(at + 1); };
  $('.back').onclick = () => go(at - 1);
  $('.skip').onclick = () => go(parts[part(at) + 1].from);
  $('.run').onclick = () => {
    if (timer) return stop();
    if (last()) go(0);
    tick();
    $('.run').textContent = 'Pause';
  };
  // Below the table on a phone, what the reader asks for has to come into sight.
  const reveal = (what, block) => side.querySelector(what)?.scrollIntoView({ block, behavior: 'smooth' });
  $('.ask').onclick = () => {
    why = !why || !!look;
    closeLook();
    stop();
    draw();
    reveal('.why', 'nearest');
  };
  $('.rules').onclick = () => {
    if (look) closeLook(); else look = lookup(book);
    stop();
    draw();
    reveal('.look', 'start');
  };
  function closeLook() { look?.leave(); look = null; }
  $('.all').onclick = () => {
    const all = names.every((_, p) => up(p));
    names.forEach((_, p) => own.set(p, !all));
    draw();
  };
  function onKey(e) {
    if (e.target.closest('select, input') || e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === 'ArrowRight') go(e.shiftKey ? parts[part(at) + 1]?.from ?? steps.length - 1 : at + 1);
    else if (e.key === 'ArrowLeft') go(e.shiftKey ? parts[Math.max(0, part(at) - (parts[part(at)].from === at ? 1 : 0))].from : at - 1);
    else return;
    e.preventDefault();
  }

  // --- the table ---------------------------------------------------------------------

  const up = p => own.get(p) ?? !!steps[at].open?.includes(p);

  // hand is what a seat holds: before a move, with the cards of the move raised.
  function hand(p) {
    const s = steps[at], now = s.hands[p] ?? [], sum = h => h.flat().sort((a, b) => a - b).join();
    if (s.seat !== p || !s.used) return { groups: now, up: [] };
    const before = steps[at - 1]?.hands[p] ?? [];
    if (sum(before) === sum([...now, s.used])) return { groups: before, up: s.used, may: s.may };
    return { groups: s.may ? [s.used, ...now] : now, up: s.used, may: s.may }; // a lesson may begin in the middle of a round
  }

  function fan(p, st) {
    let room = 0.58; // the width of the fan, in cards
    const h = hand(p), used = [...h.up], shown = up(p), e = el(`<div class="fan ${shown ? 'face' : ''} ${shown === faces.has(p) ? '' : 'turned'}"></div>`);
    h.groups.forEach((g, k) => g.forEach((c, i) => {
      if (!shown) return e.append(el(rear));
      const x = card(c, st);
      x.title = cardName(c);
      if (k && !i) x.classList.add('gap');
      if (g[i + 1] === c) x.classList.add('twin');
      room += g[i - 1] === c ? 0.16 : k && !i ? 0.6 : 0.42;
      const j = used.indexOf(c);
      if (j >= 0) { used.splice(j, 1); x.classList.add('up'); } else if (h.may && !h.may.includes(c)) x.classList.add('no');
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
    $('.fans').replaceChildren();
    $('.status').replaceChildren();
    felt.classList.toggle('board', !!s.middle.rows);
    if (s.middle.rows) return felt.replaceChildren(...s.middle.rows.map(r => row(r, st)));
    felt.replaceChildren(middle(s, st));
    $('.status').append(middle(s, st));
    names.forEach((name, p) => {
      const [x, y] = way(p), b = s.badges[p], held = (s.hands[p] ?? []).flat().length;
      const pod = el(`<button class="pod ${s.seat === p ? 'turn' : ''}" ${held ? `aria-pressed="${up(p)}" title="${up(p) ? `Turn ${name}'s cards face down` : `Look at ${name}'s cards`}"` : 'aria-disabled="true"'}>
        <span class="who">${name}${b ? `<span class="badge ${b.color === 'red' ? 'friend' : ''}" title="${b.name}">${b.mark}<span> ${b.name}</span></span>` : ''}</span>
        <span class="sub num">${held ? `<span>${held} card${held > 1 ? 's' : ''}</span>` : ''}${s.notes[p] ? `<span>${s.notes[p]}</span>` : ''}</span></button>`);
      const seat = el(`<div class="seat ${x < -0.5 ? 'west' : x > 0.5 ? 'east' : ''}" style="--x:${x};--y:${y}"></div>`);
      seat.append(pod, fan(p, st));
      seat.onclick = e => {
        if (!held) return;
        own.set(p, !up(p));
        draw();
        if (!e.detail) felt.querySelectorAll('.pod')[p].focus(); // it was the keyboard
      };
      felt.append(seat);
      if (up(p) && held) {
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

  // row is one line of a board: cards to explain something with, without anybody around.
  function row(r, st) {
    const cards = r.cards ?? [], e = el(`<div class="line ${r.mark ? 'on' : ''}"><b>${rich(r.name)}</b><div class="row ${cards.length > 6 ? 'long' : ''}" style="--n:${cards.length}"></div><span>${rich(r.text ?? '')}</span></div>`);
    cards.forEach(c => e.children[1].append(card(c, st)));
    return e;
  }

  // The middle is on both the table and the strip next to it. With "on", the stylesheet
  // takes it off a table that is too small for it.
  function middle(s, st) {
    const m = s.middle, e = el(`<div class="mid ${m.meter || m.big || (m.lines && s.trick.length && !s.pile.n) ? 'on' : ''}"></div>`);
    if (m.big) e.append(el(`<div class="big">${rich(m.big)}</div>`));
    (m.lines ?? []).forEach(t => e.append(el(`<div class="calls num">${rich(t)}</div>`)));
    if (m.meter) e.append(el(`<div class="goal"><div class="calls num">${m.meter.name} <b>${m.meter.at}</b> of ${m.meter.of}</div><div class="meter"><i style="width:${Math.min(100, (100 * m.meter.at) / m.meter.of)}%"></i></div></div>`));
    if (s.pile.cards) {
      const r = el('<div class="row bare"></div>');
      s.pile.cards.forEach(c => { const x = card(c, st); if (s.pile.faint?.includes(c)) x.classList.add('no'); r.append(x); });
      e.append(r);
    } else if (s.pile.n) {
      const layers = Math.min(7, 2 + Math.floor(s.pile.n / 20));
      e.append(el(`<div class="pile ${m.big ? 'small' : ''}"><span>${rear.repeat(layers)}</span><div class="calls num">${s.pile.n} ${s.pile.name}</div></div>`));
    }
    return e;
  }

  // --- the words -------------------------------------------------------------------------

  const lower = t => t[0].toLowerCase() + t.slice(1);

  // picks are the answers to a question, and once there is one, which was right.
  function picks(q, picked, choose) {
    const list = el('<div class="picks"></div>');
    q.picks.forEach((t, i) => {
      const b = el(`<button class="${picked === undefined ? '' : i === q.right ? 'right' : i === picked ? 'wrong' : ''}" ${picked === undefined ? '' : 'disabled'}>${rich(t)}</button>`);
      b.onclick = e => { choose(i); stop(); draw(); if (!e.detail) $('.next').focus(); };
      list.append(b);
    });
    return list;
  }

  function drawQuiz(s) {
    const q = $('.quiz'), picked = answers[at];
    q.replaceChildren();
    if (s.ask) q.append(picks(s.ask, picked, i => { answers[at] = i; }), para(s.ask.say, picked === undefined ? 'later' : ''));
  }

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
    const on = oddsOn(), about = o => book.ideas.find(x => x.id === o.idea);
    const e = el(`<section class="odds"><h3>The odds <button aria-pressed="${on}">${on ? 'On' : 'Off'}</button></h3></section>`);
    e.querySelector('button').onclick = () => { setOdds(!on); side.querySelector('.odds button').focus(); };
    if (!on) { e.append(para(`${asked.length > 1 ? `${asked.length} short questions` : 'A short question'} about chances and strategy, answered with the cards of this lesson.`, 'dim')); return e; }
    const row = el('<div class="dots"></div>');
    asked.forEach(i => {
      const o = steps[i].odds, g = guesses[i], name = about(o).name;
      const b = el(`<button class="${g === undefined ? '' : g === o.right ? 'right' : 'wrong'} ${i === at ? 'on' : ''}" title="${name}" aria-label="${name}, ${parts[part(i)].name}"></button>`);
      b.onclick = () => go(i);
      row.append(b);
    });
    e.append(row);
    const o = s.odds;
    if (!o) {
      const next = asked.find(i => i > at && guesses[i] === undefined) ?? asked.find(i => guesses[i] === undefined);
      if (next === undefined) e.append(para(asked.length > 1 ? 'You have answered all of them.' : 'You have answered it.', 'dim'));
      else {
        const b = el(`<button>Next question: ${lower(parts[part(next)].name)}</button>`);
        b.onclick = () => go(next);
        e.append(b);
      }
      return e;
    }
    e.append(para(o.ask, 'q'));
    const picked = guesses[at];
    e.append(picks(o, picked, i => { guesses[at] = i; }));
    if (picked === undefined) return e;
    const work = el('<ol></ol>');
    o.work.forEach(t => work.append(el(`<li>${rich(t)}</li>`)));
    e.append(work);
    if (o.chart) {
      e.append(el(`<h4>${o.chart.name}</h4>`));
      e.append(columns(o.chart.cols.map(c => ({ name: c.name, value: c.share, tip: `${c.label}: <b>${(100 * c.share).toFixed(1)}%</b> of rounds` })), { width: 380, show: v => Math.round(100 * v) + '%', label: o.chart.name, mark: { at: o.chart.at, text: o.chart.mark } }));
    }
    e.append(idea(about(o).name, rich(about(o).text)));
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
    $('.stage').classList.toggle('asking', !!s.ask);
    drawQuiz(s);
    $('.back').disabled = at === 0;
    $('.next').textContent = !last() ? 'Next' : after ? 'Next lesson' : 'All lessons';
    $('.skip').hidden = k === parts.length - 1;
    if (parts[k + 1]) $('.skip').innerHTML = `<span>Skip to </span>${lower(parts[k + 1].name)}`;
    $('.ask').disabled = !s.why && !why;
    $('.ask').setAttribute('aria-pressed', why && !look);
    $('.rules').setAttribute('aria-pressed', !!look);
    const all = names.every((_, p) => up(p));
    $('.all').innerHTML = `<span>${all ? 'Hide' : 'Show'} </span>all hands`;
    $('.all').setAttribute('aria-pressed', all);
    $('.all').disabled = !!s.middle.rows || !Object.values(s.hands).flat(2).length;
    faces = new Set(names.map((_, p) => p).filter(up));
    met.add(s.rule);
    fresh = false;
    reached(lesson, at + 1);
    if (look) { if (side.firstChild !== look) side.replaceChildren(look); return; }
    side.replaceChildren();
    if (why) side.append(drawWhy(s));
    if (at === 0 && (lesson.about || !done.length)) {
      const e = el(`<section><h3>${lesson.about ? lesson.title : 'How this works'}</h3></section>`);
      if (lesson.about) e.append(para(lesson.about));
      e.append(para('Click your way through it or let it run. Click a player to look at their cards. Whenever a move puzzles you, ask why. And under Rules you can look anything up.'));
      side.append(e);
    }
    side.append(drawRule(s));
    if (last()) [...(lesson.more ?? []), ...(after ? [{ text: `Next: ${after.title}`, to: link(after) }] : [])].forEach(l => side.append(el(`<a class="onward" href="${l.to}">${l.text}</a>`)));
    if (asked.length) side.append(drawOdds(s));
  }

  parts.forEach(p => { const x = el(`<button title="${p.name}" aria-label="${p.name}"><i></i></button>`); x.onclick = () => go(p.from); $('.track').append(x); });
  root.append(page);
  draw();
  addEventListener('keydown', onKey);
  addEventListener('odds', draw);
  return () => { stop(); closeLook(); hideTip(); removeEventListener('keydown', onKey); removeEventListener('odds', draw); };
}

// Of the table, the file has only what changes from one step to the next.
function whole(lesson) {
  let t = { hands: {} };
  return lesson.steps.map(s => {
    const now = { ...t, hands: { ...t.hands, ...s.hands } };
    for (const k of ['trick', 'best', 'pile', 'badges', 'notes', 'middle', 'marked']) if (k in s) now[k] = s[k];
    t = now;
    return { ...s, ...now };
  });
}
