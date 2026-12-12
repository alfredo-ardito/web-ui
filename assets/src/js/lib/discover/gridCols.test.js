import test from 'node:test';
import assert from 'node:assert/strict';
import { JSDOM } from 'jsdom';

const dom = new JSDOM('<!doctype html><body></body>', { url: 'https://webtor.io/' });
global.window = dom.window;
global.localStorage = dom.window.localStorage;
const { readCols, writeCols, normalizeCols, gridClass, CHANGED } = await import('./gridCols.js');

test('four by default; only 4, 5 and 6 are accepted', () => {
    localStorage.clear();
    assert.equal(readCols(), 4);
    for (const bad of [0, 3, 7, 'x', null, undefined, NaN]) assert.equal(normalizeCols(bad), 4);
    assert.equal(normalizeCols('6'), 6);
});

test('a choice is kept, announced, and 4 clears it', () => {
    localStorage.clear();
    const seen = [];
    dom.window.addEventListener(CHANGED, (e) => seen.push(e.detail));
    assert.equal(writeCols('5'), 5);
    assert.equal(readCols(), 5);
    writeCols(6);
    assert.equal(readCols(), 6);
    writeCols(4);
    assert.equal(readCols(), 4);
    assert.equal(JSON.parse(localStorage.getItem('discover-prefs')).gridCols, null);
    assert.deepEqual(seen, [5, 6, 4]);
});

test('the grid class keeps 2-3 columns on small screens and the choice from lg', () => {
    assert.match(gridClass(4), /grid-cols-2 sm:grid-cols-3 md:grid-cols-4 gap-4$/);
    assert.match(gridClass(5), /md:grid-cols-4 lg:grid-cols-5/);
    assert.match(gridClass(6), /md:grid-cols-4 lg:grid-cols-6/);
    assert.equal(gridClass('junk'), gridClass(4));
});
