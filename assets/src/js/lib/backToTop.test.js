import test from 'node:test';
import assert from 'node:assert/strict';
import { JSDOM } from 'jsdom';
import { shouldShow, install } from './backToTop.js';

test('shows only past the threshold', () => {
    assert.equal(shouldShow(0), false);
    assert.equal(shouldShow(400), false);
    assert.equal(shouldShow(401), true);
});

test('install toggles visibility on scroll and scrolls to the top on click', () => {
    const dom = new JSDOM('<!doctype html><body><button id="back-to-top"></button></body>');
    const { window } = dom;
    const calls = [];
    window.scrollTo = (o) => calls.push(o);
    window.matchMedia = () => ({ matches: false });
    const button = window.document.getElementById('back-to-top');
    const off = install(window.document, window);
    assert.equal(button.classList.contains('is-visible'), false);
    Object.defineProperty(window, 'scrollY', { value: 900, configurable: true });
    window.dispatchEvent(new window.Event('scroll'));
    assert.equal(button.classList.contains('is-visible'), true);
    button.click();
    assert.deepEqual(calls, [{ top: 0, behavior: 'smooth' }]);
    off();
});

test('install without the button is a no-op', () => {
    const dom = new JSDOM('<!doctype html><body></body>');
    assert.equal(typeof install(dom.window.document, dom.window), 'function');
});
