import { api, el, pct, report, signed, toast } from './table.js';
import { dot, hideTip, INK, lines, range } from './charts.js';
import { found } from './found.js';
import { idea } from './odds.js';
import { evidence, pocket } from './pocket.js';

const WHO = { seat: 'one player', landlord: 'the landlord', friend: 'the friends', peasant: 'the peasants' };
const effect = f => `${signed(f.diff)} <span class="dim">± ${f.ci.toFixed(2)}</span>`;
const verdict = f => (Math.abs(f.diff) <= f.ci ? 'no clear effect' : f.diff > 0 ? 'helps' : 'hurts');

function finding(f, scale, sizes = []) {
  const tip = `<b>${signed(f.diff, 3)} levels a round</b> (95% interval ± ${f.ci.toFixed(3)})<br>${WHO[f.scope]} wins ${pct(f.winFrom)} → ${pct(f.winTo)}<br>${f.n.toLocaleString('en')} deals, each played both ways${sizes.map(x => `<br>with ${x.players} players ${signed(x.mean, 3)} ± ${x.ci.toFixed(3)}`).join('')}`;
  const row = el(`<tr><td class="t"><b>${f.title}</b>${f.why ? `<div class="dim">${f.why}</div>` : ''}</td><td class="d"></td><td class="r num">${effect(f)}<div class="dim">${verdict(f)}</div></td><td class="r num">${pct(f.winFrom)} → ${pct(f.winTo)}</td><td class="r go"></td></tr>`);
  row.dataset.id = f.title;
  row.querySelector('.d').append(dot({ mean: f.diff, ci: f.ci }, scale, tip, sizes));
  row.querySelector('.go').append(el(`<a href="#lab?${new URLSearchParams({ scope: f.scope, field: f.field || 'rules', base: f.without, variant: f.with })}">Try it</a>`));
  return row;
}

// learning shows how the network got better the longer it played itself.
function learning(curve) {
  const start = { minutes: 0, decisions: 0, diff: null }, top = Math.max(...curve.map(p => p.diff + p.ci)), high = Math.ceil(top * 10) / 10;
  const say = p => `After <b>${Math.round(p.minutes)} minutes</b> and ${(p.decisions / 1e6).toFixed(1)} million decisions<br>${signed(p.diff)} ± ${p.ci.toFixed(2)} levels a round`;
  return [el('<h2>How the network learned</h2>'), el('<p>The tuned rules suggest the moves. The network tries several of them in the same position, plays the rounds out, and learns which ones end well. The line is what one such player gains among six who play the tuned rules.</p>'),
    lines([{ name: 'Network', color: INK.gold, points: curve.map((p, i) => ({ at: i, v: p.diff, text: say(p) })) }], { label: 'What the network gains, by training time', width: 1060, height: 210, right: 30, low: Math.min(0, ...curve.map(p => p.diff)), high, count: curve.length, show: v => signed(v, 2),
      ticks: curve.map((p, i) => ({ at: i, text: Math.round(p.minutes) + ' min' })).filter((_, i) => i % Math.ceil(curve.length / 12) === 0), tip: at => say(curve[at] ?? start) })];
}

export function playbook(root, query) {
  const page = el(`<div class="doc"><h1>Playbook</h1><p>What replaying the same deals many thousands of times says about playing well. Everything is measured among bots, so take it as good odds and not as a law about your friends.</p><div class="facts"></div><div class="body"></div></div>`);
  root.append(page);
  page.onclick = e => { // a link to evidence on this page only scrolls
    const to = e.target.closest('a[href^="#playbook?"]')?.hash.split('?')[1];
    if (to && evidence(new URLSearchParams(to).get('see'))) e.preventDefault();
  };
  Promise.all([report(), api('characters')]).then(([r, people]) => {
    const body = page.querySelector('.body');
    page.querySelector('.facts').append(pocket(r), ...found(r, people));
    if (!r.findings) { body.textContent = 'No results yet. Run: ff report'; return; }
    const sizes = f => r.sizes?.[f.title] ?? [];
    const scale = range(r.findings.flatMap(f => [{ mean: f.diff, ci: f.ci }, ...sizes(f)]));
    const best = r.findings.filter(f => Math.abs(f.diff) > f.ci), firm = best.filter(f => sizes(f).length && sizes(f).every(x => x.mean * Math.sign(f.diff) > x.ci));
    body.append(el('<h2 class="big">Ideas, one by one</h2>'), el('<p>Each idea was tested by playing the same deals twice: once ignoring it, once following it, with everything else unchanged. The effect is in levels a round for the side that follows it.</p>'),
      el(`<p class="dim">${best.length} of ${r.findings.length} ideas have a clear effect. Gold marks a clear effect; grey means the interval includes zero. Measured with ${r.players} players on deals never used for tuning.${firm.length ? ` The small 8 and 9 show the same idea at tables of that size, where ${firm.length === best.length ? 'all of them' : firm.length + ' of the ' + best.length} hold too.` : ''}</p>`));
    const luck = r.findings.length / 20;
    body.append(idea('Many tests at once', `A 95% interval misses the truth 1 time in 20. So even if none of these ${r.findings.length} ideas did anything, about ${Math.max(1, Math.round(luck))} of them would look clear by luck. Try enough ideas and something always does.${best.length > 4 * luck ? ` Here it is ${best.length}, far too many for luck.` : ''}`));
    for (const g of [...new Set(r.findings.map(f => f.group))]) {
      body.append(el(`<h2>${g}</h2>`));
      const t = el('<div class="wide"><table class="find"><thead><tr><th>Idea</th><th>Effect, levels a round</th><th class="r"></th><th class="r">Side wins</th><th></th></tr></thead><tbody></tbody></table></div>');
      r.findings.filter(f => f.group === g).sort((a, b) => b.diff - a.diff).forEach(f => t.querySelector('tbody').append(finding(f, scale, sizes(f))));
      body.append(t);
    }
    if (query.get('see')) evidence(query.get('see'));
  }).catch(e => toast(e.message));
  return hideTip;
}

// What a side of an experiment can play, apart from the characters.
const OTHERS = [{ spec: 'think40', name: 'The coach', style: 'who thinks it through', about: 'The network, but it tries its best ideas on 40 possible deals before every move.' },
  { spec: 'search40', name: 'A calculator', style: 'who simulates every move', about: 'The tuned rules, but every idea is tried on 40 possible deals first.' },
  { spec: 'join40', name: 'A careful friend', style: 'who plays it out before joining', about: 'The tuned rules, but a called card is kept until the landlord’s side wins at least half of 40 possible deals.' },
  { spec: 'told', name: 'A spy', style: 'who is told the friends', about: 'Plays the tuned rules, but knows from the start who is on which side.' },
  { spec: 'allseeing', name: 'A cheat', style: 'who sees every hand', about: 'Plays the tuned rules, but looks at everybody’s cards.' }];
const full = spec => (!spec ? 'rules' : /^(rules|learned|greedy|told|allseeing|search|think|join|count)/.test(spec) ? spec : 'rules:' + spec);
const ONLY = { landlord: 'only as landlord', friend: 'only while a card of theirs is called', peasant: 'only as a peasant' }; // the rest by the tuned rules

export function lab(root, query) {
  const page = el(`<div class="doc"><h1>Lab</h1><p>Change how someone plays, replay the same deals, and see what it is worth in levels per round.</p>
    <section class="exp"><form><div class="cols"><label>Who changes <select name="scope">${Object.entries(WHO).map(([k, v]) => `<option value="${k}">${v}</option>`).join('')}</select></label>
    <label>Everyone else plays like <select name="field"></select></label>
    <label>Players <select name="players"><option>7</option><option>8</option><option>9</option></select></label>
    <label>Deals <select name="n"><option value="2000">2,000</option><option value="10000" selected>10,000</option><option value="50000">50,000</option></select></label></div>
    <div class="two"><div><h3>From</h3><div class="ch" data-k="base"></div></div><div><h3>To</h3><div class="ch" data-k="variant"></div></div></div>
    <button class="main">Run</button></form><div class="live" aria-live="polite"></div></section>
    <div class="body"></div></div>`);
  root.append(page);
  const form = page.querySelector('form'), live = page.querySelector('.live');
  let src = null;
  const sides = {}; // what each side plays, as a function

  Promise.all([api('weights'), api('characters')]).then(([weights, people]) => {
    const styles = [...people.map(c => ({ spec: c.spec, name: c.name, style: c.style, about: c.about })), ...OTHERS];
    const pick = (sel, spec) => { // adds what isn't on the list
      const [way, role] = spec.split('@'), who = styles.find(x => x.spec === way);
      if (![...sel.options].some(o => o.value === spec)) sel.add(new Option(who && role ? `${who.name} ${who.style}, ${ONLY[role]}` : spec, spec));
      sel.value = spec;
    };
    const options = list => list.map(x => `<option value="${x.spec}">${x.name} ${x.style}</option>`).join('');
    form.field.innerHTML = options(people);
    pick(form.field, full(query.get('field')));
    form.scope.value = query.get('scope') ?? 'landlord';
    // The players who simulate are slow, so they start with fewer deals.
    const unhurried = () => { if (/search|think/.test(form.field.value + sides.base() + sides.variant())) form.n.value = 2000; };
    form.field.onchange = unhurried;
    for (const [k, start] of [['base', query.get('base') ?? ''], ['variant', query.get('variant') ?? 'BuryVoid=0']]) {
      const box = page.querySelector(`[data-k=${k}]`), rows = el('<div class="rows"></div>'), none = el('<div class="dim none"></div>');
      const style = el(`<select aria-label="Style">${options(styles)}</select>`), more = el('<button type="button">Change a weight</button>');
      const note = () => {
        const own = style.value.startsWith('rules');
        more.hidden = !own;
        none.hidden = !!rows.children.length;
        none.textContent = own ? 'The tuned strategy, unchanged' : (styles.find(x => x.spec === style.value.split('@')[0])?.about ?? '') + (style.value.includes('@') ? ' Otherwise the tuned rules.' : '');
      };
      const add = (name, value) => {
        const row = el(`<div class="chg"><select aria-label="Weight">${weights.map(x => `<option>${x.name}</option>`).join('')}</select><input aria-label="Value" size="6"><button type="button" aria-label="Remove">×</button><div class="dim"></div></div>`);
        const sel = row.querySelector('select'), inp = row.querySelector('input');
        const doc = () => { const x = weights.find(q => q.name === sel.value); row.querySelector('.dim').textContent = `${x.doc}. Tuned: ${x.value}`; if (inp.dataset.auto) inp.value = x.value; };
        sel.value = name; inp.value = value ?? weights.find(q => q.name === name).value;
        sel.onchange = () => { inp.dataset.auto = '1'; doc(); };
        row.querySelector('button').onclick = () => { row.remove(); note(); };
        doc();
        rows.append(row); note();
      };
      const set = spec => { // a character of the rules is a few changed weights
        const [kind, changes] = spec.split(':');
        rows.replaceChildren();
        pick(style, kind === 'rules' && !styles.some(x => x.spec === spec) ? 'rules' : spec);
        if (kind === 'rules') (changes ?? '').split(',').filter(Boolean).forEach(c => add(...c.split('=')));
        note();
      };
      style.onchange = () => { set(style.value); unhurried(); };
      more.onclick = () => add('Tempo');
      box.append(style, rows, none, more);
      set(full(start));
      sides[k] = () => {
        if (!style.value.startsWith('rules')) return style.value;
        const c = [...rows.children].map(r => r.querySelector('select').value + '=' + r.querySelector('input').value);
        return 'rules' + (c.length ? ':' + c.join(',') : '');
      };
    }
    unhurried();
    if (query.get('variant') !== null) form.requestSubmit();
  }).catch(e => toast(e.message));

  form.onsubmit = e => {
    e.preventDefault();
    if (!sides.variant) return;
    if (src) src.close();
    const q = new URLSearchParams({ scope: form.scope.value, players: form.players.value, n: form.n.value, field: form.field.value, base: sides.base(), variant: sides.variant(), seed: 7000000 + Math.floor(Math.random() * 1e6) * 100 });
    src = new EventSource('/api/experiment?' + q);
    const who = WHO[form.scope.value], mine = src;
    const stop = () => { mine.close(); if (src === mine) src = null; };
    src.onmessage = m => {
      const p = JSON.parse(m.data);
      if (p.error) { live.textContent = p.error; stop(); return; }
      const f = { diff: p.diff, ci: p.ci }, over = p.done >= p.n;
      const w = Math.max(0.1, Math.abs(p.diff) + p.ci) * 1.2;
      live.replaceChildren(el(`<div><div class="chance"><b class="num">${signed(p.diff)}</b><span class="dim">± ${p.ci.toFixed(2)} levels a round for ${who}${over ? ': ' + verdict(f) : ''}</span></div></div>`), dot({ mean: p.diff, ci: p.ci }, [-w, w], `${signed(p.diff, 3)} ± ${p.ci.toFixed(3)}`),
        el(`<div class="dim num">Wins ${(p.baseWin * 100).toFixed(1)}% → ${(p.varWin * 100).toFixed(1)}%. Peasant points ${p.basePts.toFixed(0)} → ${p.varPts.toFixed(0)}. ${p.done.toLocaleString('en')} of ${p.n.toLocaleString('en')} deals, ${p.seconds.toFixed(1)} s</div>`));
      const more = Math.round((p.apart / p.ci) ** 2); // deals it would take without the same cards
      if (over && more > 1 && more < Infinity) live.append(idea('The same deals', `Both ways were played with the same cards, so much of the luck cancels out. With new cards for each, this run would only be good to ±${p.apart.toFixed(3)}, and it would take ${more} times as many deals to get down to ±${p.ci.toFixed(3)}.`));
      if (over) stop();
    };
    src.onerror = () => { if (src === mine) { live.append(el('<div>The run stopped. Is the server still running?</div>')); stop(); } };
  };

  report().then(r => {
    const body = page.querySelector('.body');
    if (r.league) {
      body.append(el('<h2>League</h2>'), el(`<p>Every deal is played ${r.league.length} times, with everybody one seat further on each time, so each strategy gets every hand once. The score is how many levels a round it does better than the average of them all.</p>`));
      const t = el('<div class="wide"><table class="find"><thead><tr><th>Strategy</th><th>Levels a round</th><th class="r"></th><th class="r">Side wins</th></tr></thead><tbody></tbody></table></div>');
      const scale = range(r.league.map(x => ({ mean: x.mean, ci: x.ci })));
      [...r.league].sort((a, b) => b.mean - a.mean).forEach(x => {
        const row = el(`<tr><td><b>${x.label}</b></td><td class="d"></td><td class="r num">${signed(x.mean)} <span class="dim">± ${x.ci.toFixed(2)}</span></td><td class="r num">${pct(x.win)}</td></tr>`);
        row.querySelector('.d').append(dot(x, scale, `<b>${x.label}</b><br>${signed(x.mean, 3)} ± ${x.ci.toFixed(3)} levels a round over ${x.n.toLocaleString('en')} rounds`));
        t.querySelector('tbody').append(row);
      });
      body.append(t, idea('Confidence interval', 'The ± is a 95% interval. If the league were played again and again on new deals, the true value would lie inside about 95 times in 100. When two intervals don’t even touch, luck is hardly ever the reason.'));
    }
    if (r.versus) {
      body.append(el('<h2>Head to head</h2>'), el('<p>Somebody switches strategy while everyone else plays the tuned rules, on the same deals.</p>'));
      const t = el('<div class="wide"><table class="find"><thead><tr><th>Switch</th><th>Effect, levels a round</th><th class="r"></th><th class="r">Side wins</th><th></th></tr></thead><tbody></tbody></table></div>');
      const sizes = f => r.sizes?.[f.title] ?? [];
      const scale = range(r.versus.flatMap(f => [{ mean: f.diff, ci: f.ci }, ...sizes(f)]));
      r.versus.forEach(f => t.querySelector('tbody').append(finding(f, scale, sizes(f))));
      body.append(t);
    }
    if (r.curve?.length > 1) body.append(...learning(r.curve));
    if (r.balance) {
      body.append(el('<h2>Are the rules fair?</h2>'), el('<p>Every seat plays the tuned rules. The fair target is the number of peasant points that would split the rounds 50/50; the house rule is 120.</p>'));
      const t = el('<div class="wide"><table><thead><tr><th>Players</th><th>Kitty on the last trick</th><th class="r">Landlord team wins</th><th class="r">Peasant points</th><th class="r">Fair target</th></tr></thead><tbody></tbody></table></div>');
      r.balance.forEach(b => t.querySelector('tbody').append(el(`<tr><td>${b.players}</td><td>${b.kitty}</td><td class="r">${(b.landlord * 100).toFixed(1)}% <span class="dim">± ${(b.ci * 100).toFixed(1)}</span></td><td class="r">${b.points.toFixed(0)}</td><td class="r"><b>${b.fair}</b></td></tr>`)));
      body.append(t);
    }
  }).catch(e => toast(e.message));
  return () => { hideTip(); if (src) src.close(); };
}
