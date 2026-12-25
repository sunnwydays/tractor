import { el } from './table.js';

// The odds are notes about chance, statistics and game theory all over the app,
// next to the numbers they explain. They are hidden until somebody wants them, and
// the switch in the top bar shows them on every page.
const root = document.documentElement, knob = document.getElementById('odds');

export const oddsOn = () => root.classList.contains('odds-on');

export function setOdds(on) {
  root.classList.toggle('odds-on', on);
  localStorage.setItem('ff.odds', on);
  knob.setAttribute('aria-pressed', on);
  dispatchEvent(new Event('odds'));
}

// idea is one note: what it is called, and what it means for the numbers above it.
export const idea = (name, text) => el(`<div class="idea"><b>${name}</b> ${text}</div>`);

knob.onclick = () => {
  setOdds(!oddsOn());
  if (oddsOn()) document.querySelector('.odds, .idea')?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
};
setOdds(localStorage.getItem('ff.odds') === 'true');
