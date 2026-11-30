import test from 'node:test';
import assert from 'node:assert/strict';
import { JSDOM } from 'jsdom';
import { install } from './dimSurroundings.js';

function setup(fine = true) {
    const dom = new JSDOM('<!doctype html><body><div id="o"></div><div class="wt-player-stage wt-player--video"><b id="i"></b></div></body>');
    const { window } = dom;
    window.matchMedia = () => ({ matches: fine });
    return window;
}
const move = (w, id) => w.document.getElementById(id).dispatchEvent(new w.Event('pointermove', { bubbles: true }));

test('dims when the pointer leaves the player and clears when it returns', () => {
    const w = setup();
    const off = install(w.document, w);
    const html = w.document.documentElement;
    move(w, 'o');
    assert.equal(html.classList.contains('wt-dimmed'), true);
    move(w, 'i');
    assert.equal(html.classList.contains('wt-dimmed'), false);
    move(w, 'o');
    off();
    assert.equal(html.classList.contains('wt-dimmed'), false);
});

test('does nothing without a fine pointer', () => {
    const w = setup(false);
    install(w.document, w);
    move(w, 'o');
    assert.equal(w.document.documentElement.classList.contains('wt-dimmed'), false);
});
