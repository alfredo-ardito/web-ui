import test from 'node:test';
import assert from 'node:assert/strict';
import { JSDOM } from 'jsdom';

const dom = new JSDOM(`<!doctype html><body>
<div id="nav-status" hidden>
  <button data-nav-status-toggle aria-expanded="false"></button>
  <div id="nav-status-panel" hidden><div data-nav-status-host></div></div>
</div><p id="elsewhere">x</p></body>`, { url: 'https://webtor.io/' });
global.window = dom.window;
global.document = dom.window.document;
global.CustomEvent = dom.window.CustomEvent;
// The chip's own nodes are in nav.html; the test adds the ones it reads.
const el = document.getElementById('nav-status');
for (const n of ['speed', 'seeders', 'cache']) {
    const s = document.createElement('span');
    s.setAttribute(`data-nav-status-${n}`, '');
    el.querySelector('button').appendChild(s);
}
const { initNavStatus, chipFromView } = await import('./navStatus.js');

const status = (detail) => document.dispatchEvent(new CustomEvent('torrent-status', { detail }));
const panel = () => document.getElementById('nav-status-panel');
const toggle = () => el.querySelector('[data-nav-status-toggle]');
const moving = { moving: true, chip: { speed: '38 Mbps', seeders: '31 seeders', cache: '61%', tone: 'flow' } };

test('hidden until something moves, then the chip says speed, seeders, cache', () => {
    const stop = initNavStatus(document);
    assert.equal(el.hidden, true);
    status(moving);
    assert.equal(el.hidden, false);
    assert.equal(el.querySelector('[data-nav-status-speed]').textContent, '38 Mbps');
    assert.equal(el.querySelector('[data-nav-status-seeders]').textContent, '31 seeders');
    assert.equal(el.querySelector('[data-nav-status-cache]').textContent, '61%');
    assert.equal(el.dataset.tone, 'flow');
    status({ moving: false });
    assert.equal(el.hidden, true);
    stop();
});

test('a press opens the panel, Escape and a press elsewhere close it', () => {
    const stop = initNavStatus(document);
    status(moving);
    toggle().click();
    assert.equal(panel().hidden, false);
    assert.equal(toggle().getAttribute('aria-expanded'), 'true');
    document.dispatchEvent(new dom.window.KeyboardEvent('keydown', { key: 'Escape' }));
    assert.equal(panel().hidden, true);
    toggle().click();
    document.getElementById('elsewhere').click();
    assert.equal(panel().hidden, true);
    toggle().click();
    panel().click();
    assert.equal(panel().hidden, false, 'a press inside the panel keeps it');
    status({ moving: false });
    assert.equal(panel().hidden, true, 'nothing moving: the panel goes with the chip');
    stop();
});

test('the swarm holding the transfer back makes the chip amber, the plan pink', () => {
    const view = (tone) => ({ nodes: [{ show: true, value: '3 seeders' }, { show: true, value: '?' }], segs: [{ show: true, tone, speed: '1 Mbps' }] });
    assert.equal(chipFromView(view('swarm')).tone, 'warn');
    assert.equal(chipFromView(view('pause')).tone, 'warn');
    assert.equal(chipFromView(view('plan')).tone, 'plan');
    assert.equal(chipFromView(view('flow')).tone, 'flow');
    assert.equal(chipFromView(view('flow')).cache, '', 'an unknown cache is not shown');
    assert.equal(chipFromView(view('flow')).speed, '1 Mbps');
    assert.equal(chipFromView(null), null);
});

test('teardown hides the chip and stops listening', () => {
    const stop = initNavStatus(document);
    status(moving);
    stop();
    assert.equal(el.hidden, true);
    status(moving);
    assert.equal(el.hidden, true);
});

test('a page without the chip is left alone', () => {
    const d = new JSDOM('<body></body>').window.document;
    assert.equal(initNavStatus(d), null);
});
