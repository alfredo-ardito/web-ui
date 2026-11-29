import test from 'node:test';
import assert from 'node:assert/strict';

const store = new Map();
globalThis.sessionStorage = {
    getItem: (k) => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => store.set(k, String(v)),
    removeItem: (k) => store.delete(k),
};
const HASH = '08ada5a7a6183aae1e09d831df6748d566095a10';
const here = (path, search, y) => {
    globalThis.window = { location: { pathname: path, search }, scrollY: y };
};
const { saveHomeReturn, homeReturnFor, armHomeReturn, takeHomeScroll, resourceIdOf } = await import('./homeReturn.js');

test('the point is the list\'s address without the open title, and its scroll', () => {
    store.clear();
    here('/ru', '?type=movie&catalog-id=yts&page=2&id=tt1&season=1&tab=reviews', 1840.6);
    saveHomeReturn(HASH.toUpperCase());
    const p = homeReturnFor(HASH);
    assert.equal(p.url, '/ru?type=movie&catalog-id=yts&page=2');
    assert.equal(p.y, 1841);
});

test('only the title it was saved for gets a way back', () => {
    store.clear();
    here('/', '', 300);
    saveHomeReturn(HASH);
    assert.equal(homeReturnFor('f'.repeat(40)), null);
    assert.equal(homeReturnFor(''), null);
    store.clear();
    assert.equal(homeReturnFor(HASH), null);
});

test('the home page scrolls only after the button was pressed, and once', () => {
    store.clear();
    here('/', '?type=series', 920);
    saveHomeReturn(HASH);
    assert.equal(takeHomeScroll(), null, 'a visit that did not use the button');
    assert.ok(homeReturnFor(HASH), 'and it keeps the point');
    armHomeReturn();
    assert.equal(takeHomeScroll(), 920);
    assert.equal(takeHomeScroll(), null, 'used up');
    assert.equal(homeReturnFor(HASH), null);
});

test('a press that nothing used does not scroll a later visit', (t) => {
    store.clear();
    here('/', '', 500);
    saveHomeReturn(HASH);
    armHomeReturn();
    const now = Date.now;
    t.after(() => { Date.now = now; });
    Date.now = () => now() + 3 * 60 * 1000;
    assert.equal(takeHomeScroll(), null);
});

test('a title\'s id comes out of a link to its page', () => {
    assert.equal(resourceIdOf(`/${HASH}?file=%2FA.mkv#action=stream`), HASH);
    assert.equal(resourceIdOf(`/ru/${HASH}?file=x`), HASH);
    assert.equal(resourceIdOf('/lib/'), null);
    assert.equal(resourceIdOf(undefined), null);
});
