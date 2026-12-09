// Discover page state reducer

import { catalogFilter, catalogExtraFilters, cleanExtras, genreFor } from '../genres';

export const TYPE_PRIORITY = ['movie', 'series'];

export function sortByPriority(types, priority) {
    return [...types].sort((a, b) => {
        const ai = priority.indexOf(a);
        const bi = priority.indexOf(b);
        if (ai !== -1 && bi !== -1) return ai - bi;
        if (ai !== -1) return -1;
        if (bi !== -1) return 1;
        return a.localeCompare(b);
    });
}

// Build the flat catalog list shown in the type-tab + selector. Accepts the
// per-addon status list (from StremioClient.fetchAllManifests). Catalogs
// from addons that are currently unreachable but have a cached manifest
// are kept in the list but marked `disabled: true` — the selector renders
// them so the user sees what's missing instead of catalogs vanishing.
export function buildCatalogs(addonStatuses) {
    const catalogs = [];
    for (const a of addonStatuses) {
        if (!a.manifest) continue;
        const disabled = a.status !== 'ok';
        for (const cat of (a.manifest.catalogs || [])) {
            catalogs.push({
                id: cat.id,
                type: cat.type,
                name: cat.name || cat.id,
                addonName: a.manifest.name || 'Unknown',
                baseUrl: a.baseUrl,
                disabled,
                addonStatus: a.status,
                filter: catalogFilter(cat),
                extraFilters: catalogExtraFilters(cat),
            });
        }
    }
    return catalogs;
}

// Compact addon descriptor used by the AddonHealthChip and elsewhere in
// the UI. Pulled from per-addon status (manifest may be cached or absent).
export function buildAddons(addonStatuses) {
    return addonStatuses.map(a => {
        let host = a.baseUrl;
        try { host = new URL(a.baseUrl).hostname; } catch { /* keep raw */ }
        const m = a.manifest;
        const resources = (m?.resources || []).map(r => typeof r === 'string' ? r : r?.name).filter(Boolean);
        return {
            baseUrl: a.baseUrl,
            host,
            name: m?.name || host,
            status: a.status,
            source: a.source,
            capabilities: resources,
            lastSuccessAt: a.lastSuccessAt || null,
            error: a.error || null,
        };
    });
}

export function getCatalogsForType(catalogs, type) {
    return catalogs.filter(c => c.type === type);
}

export function getTypes(catalogs) {
    const types = [...new Set(catalogs.map(c => c.type))];
    return sortByPriority(types, TYPE_PRIORITY);
}

export function getSearchTypes(searchResults) {
    const types = [...new Set(searchResults.map(r => r.type))];
    return sortByPriority(types, TYPE_PRIORITY);
}

export function getSearchResultsForType(searchResults, type) {
    return searchResults.filter(item => item.type === type);
}

// Overlay localized title/plot (state.localized) onto grid items at render
// time. Items are NOT mutated in state — catalog/search/watchlist arrays
// get replaced wholesale on reload, so a render-time overlay survives that
// while keeping the English original as fallback.
export function overlayLocalized(items, localized) {
    if (!localized || Object.keys(localized).length === 0) return items;
    return items.map(item => {
        const loc = localized[item.id];
        if (!loc) return item;
        return {
            ...item,
            name: loc.title || item.name,
            // What the catalog called it: the Viewed tab's filter matches both.
            originalName: item.name,
            description: loc.plot || item.description,
        };
    });
}

export const initialState = {
    phase: 'loading', // 'loading' | 'ready' | 'error' | 'no-addons' | 'no-catalogs'
    errorMessage: '',
    manifests: [],
    catalogs: [],
    // Per-addon health (centralised — see buildAddons / AddonHealthChip).
    // Same source of truth used by the chip on the page header, the
    // disabled groups in CatalogSelector, and the post-fetch failure
    // surface in StreamModal.
    addons: [],
    selectedType: null,
    selectedCatalog: null,
    // The selected catalog's genre extra value (genres.js genreFor): null
    // for all genres, a year in a year catalog. In the URL as ?genre=, not
    // in discover-prefs.
    selectedGenre: null,
    // Values of the catalog's other selects (language, sort, ...), by extra name.
    selectedExtras: {},
    items: [],
    skip: 0,
    hasMore: true,
    page: 0,
    catalogLoading: false,
    // Search
    isSearchMode: false,
    searchQuery: '',
    searchResults: [],
    searchType: 'all',
    searchLoading: false,
    // Modal
    modal: null, // { view: 'loading'|'streams'|'episodes', title, poster, ... }
    // User statuses — accumulated map of IMDB id → { watched, rating }.
    // Additive-only during a session.
    userStatuses: {},
    // Localized metadata — accumulated map of video id → { title, plot }
    // from /discover/localize (server enrichment pipeline). Additive-only,
    // overlaid onto grid items / modal at render time. Always empty for
    // English sessions.
    localized: {},
    // Watchlist slice — ids in Set form for O(1) bookmark-badge lookups in
    // every card, items in adapted Cinemeta shape for the filtered grid.
    // The toggle UI flips watchlistFilterEnabled; AI/catalog/search results
    // remain visible (and bookmark-aware) regardless. itemsLoaded gates the
    // lazy fetch so we don't refetch the grid every time the toggle is
    // turned on. Limit comes from the server (free-tier soft cap, -1 means
    // unlimited for paid).
    watchlistIds: new Set(),
    watchlistItems: [],
    watchlistItemsLoaded: false,
    watchlistFilterEnabled: false,
    watchlistLimit: -1,
    // Viewed tab: movies watched to the end or marked as watched. A third
    // mode next to catalog and watchlist; never on together with the
    // watchlist filter. Reloaded on every entry so a film just finished shows.
    viewedItems: [],
    viewedItemsLoaded: false,
    viewedFilterEnabled: false,
    // 'all' | 'movie' | 'series' — mirrors searchType so we can reuse the
    // SearchTabs component (counts + chip styling) for the watchlist view.
    watchlistType: 'all',
    // 'grid' | 'calendar'. The calendar view is a series-only mode that
    // re-renders the current displayItems as a timeline of upcoming/recent
    // episodes (see CalendarView). Hydrated from prefs in INIT_SUCCESS.
    viewMode: 'grid',
};

export function discoverReducer(state, action) {
    switch (action.type) {
        case 'INIT_SUCCESS': {
            const { manifests, catalogs, selectedType, selectedCatalog, addons, viewMode } = action;
            return {
                ...state,
                phase: 'ready', manifests, catalogs,
                addons: addons || state.addons,
                selectedType, selectedCatalog,
                selectedGenre: genreFor(selectedCatalog, action.selectedGenre),
                selectedExtras: cleanExtras(selectedCatalog, action.selectedExtras),
                viewMode: viewMode || state.viewMode,
            };
        }
        case 'SET_VIEW_MODE':
            return { ...state, viewMode: action.viewMode };
        case 'ADDONS_UPDATED':
            return { ...state, addons: action.addons };
        case 'INIT_ERROR':
            return { ...state, phase: 'error', errorMessage: action.message };
        case 'SET_PHASE':
            return { ...state, phase: action.phase, errorMessage: action.message || '' };
        case 'SELECT_TYPE': {
            // action.catalog: the one remembered for this type, else the first.
            const selectedCatalog = action.catalog || getCatalogsForType(state.catalogs, action.selectedType)[0] || null;
            return { ...state, selectedType: action.selectedType, selectedCatalog, selectedGenre: genreFor(selectedCatalog, action.genre), selectedExtras: cleanExtras(selectedCatalog, action.extras), items: [], skip: 0, hasMore: true, page: 0 };
        }
        case 'SELECT_CATALOG':
            // action.genre / action.extras: what the catalog is opened with (the
            // ones left on it); none, the catalog's own defaults.
            return { ...state, selectedCatalog: action.catalog, selectedGenre: genreFor(action.catalog, action.genre), selectedExtras: cleanExtras(action.catalog, action.extras), items: [], skip: 0, hasMore: true, page: 0 };
        case 'SELECT_GENRE': {
            // A value the catalog doesn't offer lands on its default, and
            // the same value again is no change — popstate dispatches this
            // on every catalog-mode step, a modal close included.
            const selectedGenre = genreFor(state.selectedCatalog, action.genre);
            if (selectedGenre === state.selectedGenre) return state;
            return { ...state, selectedGenre, items: [], skip: 0, hasMore: true, page: 0 };
        }
        case 'SET_EXTRAS': {
            // action.extras is the whole set (a link or popstate), validated
            // against the catalog; unchanged is no change.
            const selectedExtras = cleanExtras(state.selectedCatalog, action.extras);
            if (JSON.stringify(selectedExtras) === JSON.stringify(state.selectedExtras)) return state;
            return { ...state, selectedExtras, items: [], skip: 0, hasMore: true, page: 0 };
        }
        case 'CATALOG_LOADING':
            return { ...state, catalogLoading: true };
        case 'CATALOG_LOADED': {
            const newItems = action.append ? [...state.items, ...action.items] : action.items;
            const newPage = action.append ? state.page + 1 : 0;
            return { ...state, catalogLoading: false, items: newItems, hasMore: action.hasMore, skip: newItems.length, page: newPage };
        }
        case 'CATALOG_ERROR':
            return state.items.length > 0
                ? { ...state, catalogLoading: false }
                : { ...state, catalogLoading: false, phase: 'error', errorMessage: action.message };
        case 'SEARCH_START':
            // Search always exits the watchlist filter — search runs against
            // Cinemeta + the user's catalogs, not the local saved list.
            return { ...state, isSearchMode: true, searchQuery: action.query, searchResults: [], searchLoading: true, searchType: 'all', watchlistFilterEnabled: false, viewedFilterEnabled: false };
        case 'SEARCH_RESULTS':
            return { ...state, searchLoading: false, searchResults: action.results };
        case 'SELECT_SEARCH_TYPE':
            return { ...state, searchType: action.searchType };
        case 'EXIT_SEARCH': {
            // Back to the catalog the search was started from: search leaves
            // the selection alone, so it is still there. Only when that
            // catalog is gone (addon removed meanwhile) or nothing was
            // selected does it fall to the first type and catalog.
            const types = getTypes(state.catalogs);
            const cur = state.selectedCatalog;
            const stillThere = cur && state.selectedType && getCatalogsForType(state.catalogs, state.selectedType)
                .some(c => c.baseUrl === cur.baseUrl && c.id === cur.id);
            const selectedType = stillThere ? state.selectedType : (types[0] || null);
            const selectedCatalog = stillThere ? cur : (selectedType ? getCatalogsForType(state.catalogs, selectedType)[0] : null);
            // Filters the caller names win; otherwise the ones it was left on.
            const genre = 'genre' in action ? action.genre : (stillThere ? state.selectedGenre : null);
            const extras = 'extras' in action ? action.extras : (stillThere ? state.selectedExtras : {});
            return {
                ...state,
                isSearchMode: false, searchQuery: '', searchResults: [], searchType: 'all', searchLoading: false,
                selectedType, selectedCatalog, selectedGenre: genreFor(selectedCatalog, genre), selectedExtras: cleanExtras(selectedCatalog, extras), items: [], skip: 0, hasMore: true, page: 0,
            };
        }
        case 'SHOW_MODAL':
            return { ...state, modal: action.modal };
        case 'CLOSE_MODAL':
            return { ...state, modal: null };
        case 'USER_STATUSES_MERGED': {
            if (!action.statuses || Object.keys(action.statuses).length === 0) return state;
            return { ...state, userStatuses: { ...state.userStatuses, ...action.statuses } };
        }
        case 'LOCALIZED_MERGED': {
            if (!action.localized || Object.keys(action.localized).length === 0) return state;
            return { ...state, localized: { ...state.localized, ...action.localized } };
        }

        // --- Watchlist slice ---
        case 'WATCHLIST_IDS_LOADED': {
            // Initial / cheap prefetch: just the ids, used for bookmark
            // badge highlighting on every IMDB card. Doesn't unblock the
            // filter view — that needs full items.
            const ids = new Set(action.ids || []);
            return { ...state, watchlistIds: ids, watchlistLimit: action.limit ?? state.watchlistLimit };
        }
        case 'WATCHLIST_ITEMS_LOADED': {
            const ids = new Set(action.ids || []);
            return {
                ...state,
                watchlistIds: ids,
                watchlistItems: action.items || [],
                watchlistItemsLoaded: true,
                watchlistLimit: action.limit ?? state.watchlistLimit,
            };
        }
        case 'WATCHLIST_FILTER_TOGGLE':
            // Reset the type filter when leaving the view so a fresh open
            // starts from "All" — mirrors how SearchTabs behaves on a new
            // search.
            return { ...state, watchlistFilterEnabled: !state.watchlistFilterEnabled, viewedFilterEnabled: false, watchlistType: 'all' };
        case 'WATCHLIST_FILTER_SET':
            return { ...state, watchlistFilterEnabled: !!action.enabled, viewedFilterEnabled: false, watchlistType: 'all' };
        case 'VIEWED_FILTER_SET':
            return {
                ...state,
                viewedFilterEnabled: !!action.enabled,
                watchlistFilterEnabled: false,
                watchlistType: 'all',
                viewedItemsLoaded: action.enabled ? false : state.viewedItemsLoaded,
            };
        case 'VIEWED_ITEMS_LOADED':
            return { ...state, viewedItems: action.items || [], viewedItemsLoaded: true };
        case 'SELECT_WATCHLIST_TYPE':
            return { ...state, watchlistType: action.watchlistType };
        case 'WATCHLIST_ADD': {
            // Optimistic insert on the user's bookmark click. The full item
            // (id + type) lands at the top of the grid so the watchlist
            // view feels instant, even before the server responds.
            const ids = new Set(state.watchlistIds);
            ids.add(action.item.id);
            const exists = state.watchlistItems.some(it => it.id === action.item.id);
            const items = exists ? state.watchlistItems : [action.item, ...state.watchlistItems];
            return { ...state, watchlistIds: ids, watchlistItems: items };
        }
        case 'WATCHLIST_REMOVE': {
            // Optimistic delete: drop from both the id set and the items
            // grid. If the server later 5xxs, the parent can dispatch
            // WATCHLIST_ADD to roll back.
            const ids = new Set(state.watchlistIds);
            ids.delete(action.videoId);
            const items = state.watchlistItems.filter(it => it.id !== action.videoId);
            return { ...state, watchlistIds: ids, watchlistItems: items };
        }

        default:
            return state;
    }
}
