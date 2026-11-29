import test from 'node:test';
import assert from 'node:assert/strict';

import { discoverReducer, initialState, buildCatalogs } from './components/discoverReducer.js';

const store = new Map();
globalThis.localStorage = {
    getItem: (k) => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => store.set(k, String(v)),
};
const { rememberCatalog, rememberedCatalog, loadPrefs } = await import('./prefs.js');

const catalogs = buildCatalogs([
    { baseUrl: 'https://cinemeta.test', status: 'ok', manifest: { name: 'cinemeta', catalogs: [
        { type: 'movie', id: 'top' }, { type: 'series', id: 'top' },
    ] } },
    { baseUrl: 'https://yts.test', status: 'ok', manifest: { name: 'yts', catalogs: [
        { type: 'movie', id: 'yts' },
    ] } },
]);
const movies = catalogs.filter((c) => c.type === 'movie');
const [cinemetaMovies, yts] = movies;

test('each type remembers its own catalog', () => {
    store.clear();
    rememberCatalog('movie', yts);
    rememberCatalog('series', catalogs.find((c) => c.type === 'series'));
    assert.equal(rememberedCatalog('movie', movies), yts);
    assert.equal(rememberedCatalog('series', catalogs.filter((c) => c.type === 'series')).id, 'top');
    assert.deepEqual(Object.keys(loadPrefs().catalogs).sort(), ['movie', 'series']);
});

test('nothing is remembered for a type, or the catalog is gone: null', () => {
    store.clear();
    assert.equal(rememberedCatalog('movie', movies), null);
    rememberCatalog('movie', yts);
    assert.equal(rememberedCatalog('movie', [cinemetaMovies]), null);
});

test('SELECT_TYPE opens the given catalog, the first one otherwise', () => {
    const ready = discoverReducer(initialState, {
        type: 'INIT_SUCCESS', catalogs, selectedType: 'series', selectedCatalog: catalogs.find((c) => c.type === 'series'), addons: [],
    });
    assert.equal(discoverReducer(ready, { type: 'SELECT_TYPE', selectedType: 'movie', catalog: yts }).selectedCatalog, yts);
    assert.equal(discoverReducer(ready, { type: 'SELECT_TYPE', selectedType: 'movie' }).selectedCatalog, cinemetaMovies);
});
