import { card, el } from './table.js';
import { oddsOn } from './odds.js';

// The book is everything the Learn page has to say: the lessons, the rules and the
// words of a game. This is what surrounds a lesson: the list of all of them, and a
// place to look things up.
let text;
export const book = () => (text ??= fetch('data/learn.json').then(r => r.json()).catch(e => { text = null; throw e; }));

// --- text ------------------------------------------------------------------------------

// rich shows cards within a sentence as small cards.
export const rich = t => t.replace(/[&<>]/g, c => `&#${c.charCodeAt(0)};`).replaceAll("'", '’').replace(/(10|[2-9JQKA])?([♠♥♣♦])/g, (_, r, s) => {
  const red = '♥♦'.includes(s);
  return r ? `<span class="chit ${red ? 'red' : ''}">${r}${s}</span>` : red ? `<span class="sred">${s}</span>` : s;
});
export const para = (t, cls = '') => el(`<p class="${cls}">${rich(t)}</p>`);
export const rear = '<i class="rear"></i>'; // the back of a card

// --- how far the reader is ---------------------------------------------------------------

// This stays in the browser: the lessons that are done, and the last place.
const KEY = 'ff.learn';
export function progress() {
  try { return { done: [], at: null, ...JSON.parse(localStorage.getItem(KEY)) }; } catch { return { done: [], at: null }; }
}
export function reached(lesson, step) {
  const p = progress();
  if (step === lesson.steps.length && !p.done.includes(lesson.id)) p.done.push(lesson.id);
  localStorage.setItem(KEY, JSON.stringify({ done: p.done, at: { lesson: lesson.id, step } }));
}
export const link = (lesson, step = 1) => `#learn?lesson=${lesson.id}&step=${step}`;

// --- the list of lessons -------------------------------------------------------------------

export function contents(root, b) {
  const { done, at } = progress(), left = b.lessons.filter(l => !done.includes(l.id));
  const begun = left.find(l => l.id === at?.lesson && at.step > 1), next = begun ?? left[0];
  const page = el(`<div class="play learn home"><section class="stage">
    <div class="intro"><h1>${b.title}</h1><p>${rich(b.about)}</p><button class="main"></button><button class="jump">Look up a rule or a word</button></div>
    <div class="felt"></div></section><aside class="side"></aside></div>`);
  const go = page.querySelector('.main');
  go.textContent = begun ? `Go on with “${next.title}”, step ${at.step}` : next ? `${done.length ? 'Next' : 'Start'}: ${next.title}` : 'Play a round';
  go.onclick = () => { location.hash = begun ? link(next, at.step) : next ? link(next) : '#play'; };
  b.lessons.forEach((l, i) => {
    const e = el(`<a class="lesson ${l === next ? 'next' : ''}" href="${link(l)}"><span class="row"></span>
      <span><b><i class="num">${i + 1}</i> ${l.title}</b><span>${rich(l.line)}</span><small class="num">${l.steps.length} steps${done.includes(l.id) ? ' <em>✓ Done</em>' : ''}</small></span></a>`);
    l.cover.forEach(c => e.firstChild.append(c < 0 ? el(rear) : card(c)));
    page.querySelector('.felt').append(e);
  });
  const look = lookup(b);
  page.querySelector('.side').append(look);
  page.querySelector('.jump').onclick = () => look.scrollIntoView({ block: 'start', behavior: 'smooth' }); // it is far down on a phone
  root.append(page);
  return look.leave;
}

// --- looking things up ----------------------------------------------------------------------

// plain makes "zhuāng jiā" easy to type. The spaces go as well, see below.
const plain = t => t.normalize('NFD').replace(/\p{M}/gu, '').replaceAll('’', "'").toLowerCase();

// lookup has the rules, the words and, if the odds are on, the ideas behind them.
export function lookup(b) {
  const e = el(`<section class="look"><h3>Look it up</h3><input type="search" placeholder="A rule, a word, 庄家 …" aria-label="Search the rules and the words">
    <div class="tabs"></div><div class="found"></div></section>`);
  const box = e.querySelector('input'), found = e.querySelector('.found');
  let tab = 'Rules';

  const example = {}; // rule -> the first step that shows it
  b.lessons.forEach(l => l.steps.forEach((s, i) => { if (s.new) example[s.rule] ??= { l, to: link(l, i + 1) }; }));

  const kinds = {
    Rules: { all: b.rules, show(r, open) {
      const x = el(`<details ${open ? 'open' : ''}><summary>${rich(r.name)}${r.term ? ` <span lang="zh">${r.term}</span>` : ''}</summary>${para(r.text).outerHTML}</details>`), at = example[r.id];
      if (at) x.append(el(`<a href="${at.to}">See it in “${at.l.title}”</a>`));
      return x;
    } },
    Words: { all: b.words, show: w => el(`<div class="word"><b>${rich(w.name)}</b>${w.term ? ` <span lang="zh">${w.term}</span>` : ''}${w.say ? ` <i>${w.say}</i>` : ''}${para(w.text).outerHTML}</div>`) },
    Odds: { all: b.ideas, show: (i, open) => el(`<details ${open ? 'open' : ''}><summary>${rich(i.name)}</summary>${para(i.text).outerHTML}</details>`) },
  };
  for (const k of Object.values(kinds)) k.all = k.all.map(x => ({ x, name: plain(`${x.name} ${x.term ?? ''} ${x.say ?? ''} ${(x.say ?? '').replaceAll(' ', '')}`), text: plain(x.text) }));

  function draw() {
    const on = Object.keys(kinds).filter(k => k !== 'Odds' || oddsOn()), want = plain(box.value).split(/\s+/).filter(Boolean);
    if (!on.includes(tab)) tab = 'Rules';
    found.replaceChildren();
    e.querySelector('.tabs').hidden = want.length > 0;
    e.querySelector('.tabs').replaceChildren(...on.map(k => {
      const t = el(`<button aria-pressed="${k === tab}">${k}</button>`);
      t.onclick = () => { tab = k; draw(); e.querySelector('[aria-pressed=true]').focus(); };
      return t;
    }));
    if (!want.length) {
      kinds[tab].all.forEach(({ x }) => { if (x.part) found.append(el(`<h4>${x.part}</h4>`)); found.append(kinds[tab].show(x)); });
      return;
    }
    on.forEach(k => { // what has it in the name comes first
      const hits = kinds[k].all.filter(h => want.every(w => h.name.includes(w) || h.text.includes(w)));
      const named = h => want.every(w => h.name.includes(w));
      if (hits.length) found.append(el(`<h4>${k}</h4>`), ...[...hits.filter(named), ...hits.filter(h => !named(h))].map(h => kinds[k].show(h.x, true)));
    });
    if (!found.firstChild) found.append(el('<p class="dim">Nothing found.</p>'));
  }
  box.oninput = draw;
  draw();
  addEventListener('odds', draw);
  e.leave = () => removeEventListener('odds', draw);
  return e;
}
