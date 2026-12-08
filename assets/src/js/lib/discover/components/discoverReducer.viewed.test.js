import test from 'node:test';
import assert from 'node:assert/strict';

import { discoverReducer, initialState } from './discoverReducer.js';

// The Viewed slice: a third mode next to catalog and watchlist. The three are
// exclusive; entering Viewed asks for a fresh load every time.

const film = { id: 'tt1', type: 'movie', name: 'Clayface' };

test('Viewed starts off and empty', () => {
    assert.equal(initialState.viewedFilterEnabled, false);
    assert.deepEqual(initialState.viewedItems, []);
    assert.equal(initialState.viewedItemsLoaded, false);
});

test('opening Viewed turns the watchlist view off and asks for a load', () => {
    const wl = discoverReducer(initialState, { type: 'WATCHLIST_FILTER_SET', enabled: true });
    const next = discoverReducer({ ...wl, viewedItemsLoaded: true }, { type: 'VIEWED_FILTER_SET', enabled: true });
    assert.equal(next.viewedFilterEnabled, true);
    assert.equal(next.watchlistFilterEnabled, false);
    assert.equal(next.viewedItemsLoaded, false, 'each entry reloads, so a film just finished shows');
});

test('opening the watchlist turns Viewed off', () => {
    const v = discoverReducer(initialState, { type: 'VIEWED_FILTER_SET', enabled: true });
    const next = discoverReducer(v, { type: 'WATCHLIST_FILTER_SET', enabled: true });
    assert.equal(next.watchlistFilterEnabled, true);
    assert.equal(next.viewedFilterEnabled, false);
    assert.equal(discoverReducer(v, { type: 'WATCHLIST_FILTER_TOGGLE' }).viewedFilterEnabled, false);
});

test('going back to the catalog turns Viewed off and keeps its loaded list', () => {
    let s = discoverReducer(initialState, { type: 'VIEWED_FILTER_SET', enabled: true });
    s = discoverReducer(s, { type: 'VIEWED_ITEMS_LOADED', items: [film] });
    const back = discoverReducer(s, { type: 'VIEWED_FILTER_SET', enabled: false });
    assert.equal(back.viewedFilterEnabled, false);
    assert.equal(back.viewedItemsLoaded, true);
    assert.deepEqual(back.viewedItems, [film]);
});

test('VIEWED_ITEMS_LOADED stores the list; a missing list is empty', () => {
    const s = discoverReducer(initialState, { type: 'VIEWED_ITEMS_LOADED', items: [film] });
    assert.deepEqual(s.viewedItems, [film]);
    assert.equal(s.viewedItemsLoaded, true);
    assert.deepEqual(discoverReducer(initialState, { type: 'VIEWED_ITEMS_LOADED' }).viewedItems, []);
});

test('a search leaves the Viewed view', () => {
    const v = discoverReducer(initialState, { type: 'VIEWED_FILTER_SET', enabled: true });
    const next = discoverReducer(v, { type: 'SEARCH_START', query: 'matrix' });
    assert.equal(next.viewedFilterEnabled, false);
    assert.equal(next.isSearchMode, true);
});
