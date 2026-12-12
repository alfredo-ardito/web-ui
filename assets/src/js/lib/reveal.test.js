// lib/reveal.js reveal: what a job start produces is brought into view
// -- as little as possible, and never against the viewer.
import test from 'node:test';
import assert from 'node:assert/strict';
import { JSDOM } from 'jsdom';

const dom = new JSDOM(`<!doctype html><body>
    <div id="log"></div>
    <div id="wide-log"><div class="wt-player-stage"><div class="wt-player wt-player--video"></div></div></div>
    <dialog open><div id="in-dialog"></div></dialog>
</body>`, { url: 'https://webtor.io/' });
const w = dom.window;
global.window = w;
global.document = w.document;

const { reveal, notePress, NAVBAR_H } = await import('./reveal.js');

// jsdom has no layout: the box, the window and the scroll are given.
w.innerHeight = 844;
let reduced = false;
w.matchMedia = (q) => ({ matches: reduced && q.includes('reduce') });
const scrolls = [];
w.scrollTo = (opts) => scrolls.push(opts);
function box(el, top, height) {
    el.getBoundingClientRect = () => ({ top, bottom: top + height, height });
}
const log = w.document.getElementById('log');
function fresh() {
    scrolls.length = 0;
    reduced = false;
    notePress(w);
}

test('already wholly in view: nothing moves', () => {
    fresh();
    box(log, 700, 94);
    assert.equal(reveal(log), false);
    assert.deepEqual(scrolls, []);
});

test('below the fold: its bottom is brought to the fold, smoothly', () => {
    fresh();
    box(log, 775, 94); // the measured log on a 390x844 phone
    assert.equal(reveal(log), true);
    assert.deepEqual(scrolls, [{ top: 775 + 94 - (844 - 12), behavior: 'smooth' }]);
});

test('taller than the space: its top, not its bottom, under the navbar', () => {
    fresh();
    box(log, 692, 900); // taller than 844 - navbar
    reveal(log);
    assert.equal(scrolls[0].top, 692 - (NAVBAR_H + 12));
});

test('inside a dialog: its own box scrolls, the page does not', () => {
    fresh();
    const el = w.document.getElementById('in-dialog');
    box(el, 900, 100);
    assert.equal(reveal(el), false);
    assert.deepEqual(scrolls, []);
});

test('the viewer scrolled after the press: left where they went, until the next press', () => {
    fresh();
    box(log, 900, 94);
    w.dispatchEvent(new w.WheelEvent('wheel', { deltaY: 100 }));
    assert.equal(reveal(log), false, 'a wheel');
    notePress(w);
    w.dispatchEvent(new w.KeyboardEvent('keydown', { key: 'PageDown' }));
    assert.equal(reveal(log), false, 'a scroll key');
    notePress(w);
    assert.equal(reveal(log), true, 'a new press brings it back');
});

test('reduced motion: an instant scroll -- not auto, which follows html.scroll-smooth', () => {
    fresh();
    reduced = true;
    box(log, 900, 94);
    reveal(log);
    assert.equal(scrolls[0].behavior, 'instant');
});

test('a touch scroll is the viewer going somewhere; Space on a button and keys in a field are not', () => {
    box(log, 900, 94);
    fresh();
    w.dispatchEvent(new w.Event('touchmove'));
    assert.equal(reveal(log), false, 'touch');
    fresh();
    const btn = w.document.createElement('button');
    w.document.body.appendChild(btn);
    btn.dispatchEvent(new w.KeyboardEvent('keydown', { key: ' ', bubbles: true }));
    assert.equal(reveal(log), true, 'Space presses a button, it does not scroll');
    fresh();
    const input = w.document.createElement('input');
    w.document.body.appendChild(input);
    input.dispatchEvent(new w.KeyboardEvent('keydown', { key: 'PageDown', bubbles: true }));
    assert.equal(reveal(log), true, 'keys in a field are typing');
    fresh();
    const link = w.document.createElement('a');
    link.href = '/legal/tos';
    w.document.body.appendChild(link);
    link.dispatchEvent(new w.KeyboardEvent('keydown', { key: ' ', bubbles: true }));
    assert.equal(reveal(log), false, 'Space on a link scrolls the page');
    link.remove();
    btn.remove();
    input.remove();
});

// The stretched player (html.wt-wide) opens centred between the navbar and
// the window's bottom, even when it is already wholly in view.
test('stretched player: centred under the navbar, whatever it showed before', () => {
    fresh();
    const wideLog = w.document.getElementById('wide-log');
    const stage = wideLog.querySelector('.wt-player-stage');
    w.document.documentElement.classList.add('wt-wide');
    try {
        box(stage, 120, 600); // wholly in view, but high: room is 844 - 72 = 772
        assert.equal(reveal(wideLog), true);
        // centred: top should be 72 + (772 - 600) / 2 = 158; now 120 -> scroll up by 38
        assert.deepEqual(scrolls, [{ top: -38, behavior: 'smooth' }]);
        fresh();
        box(stage, 158, 600);
        assert.equal(reveal(wideLog), false, 'already centred: nothing moves');
        fresh();
        box(stage, 700, 900); // taller than the room: its top under the navbar
        reveal(wideLog);
        assert.equal(scrolls[0].top, 700 - NAVBAR_H);
    } finally {
        w.document.documentElement.classList.remove('wt-wide');
    }
});

test('not stretched: a player already in view is left alone', () => {
    fresh();
    const wideLog = w.document.getElementById('wide-log');
    box(wideLog.querySelector('.wt-player-stage'), 120, 600);
    box(wideLog, 120, 600);
    assert.equal(reveal(wideLog), false);
    assert.deepEqual(scrolls, []);
});
