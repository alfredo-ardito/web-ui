import test from 'node:test';
import assert from 'node:assert/strict';
import { JSDOM } from 'jsdom';
import { normalizePos, cssValue, applyTo } from './subtitle-position.js';
import { loadPrefs, savePrefs } from './player-prefs.js';

test('normalizePos clamps, rounds, and rejects junk', () => {
    assert.equal(normalizePos(12.6), 13);
    assert.equal(normalizePos(-5), 0);
    assert.equal(normalizePos(99), 40);
    assert.equal(normalizePos(null), null);
    assert.equal(normalizePos('8'), null);
    assert.equal(normalizePos(NaN), null);
});

test('cssValue and applyTo set and clear the variable', () => {
    const el = new JSDOM('<div></div>').window.document.querySelector('div');
    applyTo(el, 12);
    assert.equal(el.style.getPropertyValue('--wt-sub-bottom'), '12%');
    applyTo(el, null);
    assert.equal(el.style.getPropertyValue('--wt-sub-bottom'), '');
    assert.equal(cssValue(undefined), null);
});

test('prefs keep subPos, default null, junk reads as null', () => {
    const store = new Map();
    const storage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v) };
    assert.equal(loadPrefs(storage).subPos, null);
    savePrefs({ subPos: 15 }, storage);
    assert.equal(loadPrefs(storage).subPos, 15);
    savePrefs({ subPos: 'x' }, storage);
    assert.equal(loadPrefs(storage).subPos, null);
});
