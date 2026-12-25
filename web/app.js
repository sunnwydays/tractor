import { play } from './play.js';
import { learn } from './learn.js';
import { watch } from './watch.js';
import { train } from './train.js';
import { matches } from './matches.js';
import { town } from './town.js';
import { lab, playbook } from './lab.js';

const pages = { play, learn, train, watch, matches, town, lab, playbook };
let leave = null;

function route() {
  const [name, query] = (location.hash.slice(1) || 'play').split('?');
  const page = pages[name] ? name : 'play';
  if (leave) leave();
  document.querySelectorAll('nav a').forEach(a => a.classList.toggle('on', a.hash === '#' + page));
  document.querySelector('nav .on').scrollIntoView({ block: 'nearest', inline: 'nearest' }); // on a narrow screen the links scroll
  const root = document.getElementById('page');
  root.replaceChildren();
  root.scrollTop = 0;
  leave = pages[page](root, new URLSearchParams(query)) || null;
}
addEventListener('hashchange', route);
route();
