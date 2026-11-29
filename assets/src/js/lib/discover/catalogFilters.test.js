import test from 'node:test';
import assert from 'node:assert/strict';

const store = new Map();
globalThis.localStorage = {
    getItem: (k) => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => store.set(k, String(v)),
};
const { startingFilters, rememberFilters, savedFilters } = await import('./catalogFilters.js');

const yts = {
    baseUrl: 'https://yts.test', id: 'yts',
    filter: { mode: 'genre', options: ['Action', 'Drama'] },
    extraFilters: [
        { name: 'sort', options: ['Newest added', 'Top rated'] },
        { name: 'language', options: ['English', 'Italian', 'Russian'] },
        { name: 'year', options: ['2026', '2025'] },
    ],
};
const other = { baseUrl: 'https://other.test', id: 'top', filter: null, extraFilters: [{ name: 'language', options: ['English'] }] };

test('nothing left on the catalog and no profile language: opens plain', () => {
    store.clear();
    assert.deepEqual(startingFilters(yts), { genre: null, extras: {} });
});

test('the profile language fills a language select with no value', () => {
    store.clear();
    assert.deepEqual(startingFilters(yts, 'Italian').extras, { language: 'Italian' });
    assert.deepEqual(startingFilters(other, 'Italian').extras, {}, 'a language the catalog does not offer');
});

test('what was left on the catalog comes back, a chosen language over the profile\'s', () => {
    store.clear();
    rememberFilters(yts, { genre: 'Drama', extras: { sort: 'Top rated', language: 'Russian', year: '2025' } });
    assert.deepEqual(startingFilters(yts, 'Italian'), { genre: 'Drama', extras: { sort: 'Top rated', language: 'Russian', year: '2025' } });
    assert.equal(startingFilters(other).genre, null, 'each catalog keeps its own');
});

test('a language cleared on purpose stays empty; choosing one again lifts that', () => {
    store.clear();
    rememberFilters(yts, { genre: null, extras: { sort: 'Top rated' }, cleared: 'language' });
    assert.deepEqual(startingFilters(yts, 'Italian').extras, { sort: 'Top rated' });
    assert.deepEqual(savedFilters(yts).unset, ['language']);
    rememberFilters(yts, { genre: null, extras: { sort: 'Top rated', language: 'English' } });
    assert.deepEqual(savedFilters(yts).unset, []);
});

test('touching another select does not stop the profile language from filling in', () => {
    store.clear();
    rememberFilters(yts, { genre: 'Action', extras: {} });
    assert.deepEqual(startingFilters(yts, 'English'), { genre: 'Action', extras: { language: 'English' } });
});

test('values the catalog no longer offers are dropped', () => {
    store.clear();
    rememberFilters(yts, { genre: 'Gone', extras: { sort: 'Gone', year: '2026' } });
    assert.deepEqual(startingFilters(yts), { genre: null, extras: { year: '2026' } });
});
