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

test('between two segments the chip says what rests, not the viewer\'s dash', () => {
    const v = { nodes: [], segs: [{ show: true, tone: 'pause', speed: 'buffer full' }, { show: true, tone: 'flow', speed: '—' }] };
    assert.equal(chipFromView(v).speed, 'buffer full');
    v.segs[1] = { show: true, tone: 'flow', on: true, speed: '12 Mbps' };
    assert.equal(chipFromView(v).speed, '12 Mbps');
});

test('a bare dash is not shown as a speed', () => {
    const v = { nodes: [{ show: true, value: '0 seeders' }], segs: [{ show: true, tone: 'off', speed: '— Mbps' }] };
    assert.equal(chipFromView(v).speed, '');
    assert.equal(chipFromView(v).seeders, '0 seeders');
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

test('the navbar drawn again by a page swap: the next message fills the new chip', () => {
    const stop = initNavStatus(document);
    status(moving);
    const fresh = el.cloneNode(true);
    fresh.hidden = true;
    fresh.querySelector('[data-nav-status-speed]').textContent = '';
    el.replaceWith(fresh);
    status({ ...moving, chip: { ...moving.chip, speed: '9 Mbps' } });
    const now = document.getElementById('nav-status');
    assert.notEqual(now, el);
    assert.equal(now.hidden, false);
    assert.equal(now.querySelector('[data-nav-status-speed]').textContent, '9 Mbps');
    now.querySelector('[data-nav-status-toggle]').click();
    assert.equal(now.querySelector('#nav-status-panel').hidden, false, 'the new chip opens too');
    stop();
    now.replaceWith(el);
});
