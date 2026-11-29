// What a catalog is opened with: the genre and the other selects (sort,
// language, year, ...) the viewer left on it, kept per catalog in
// localStorage, and -- for a "language" select nobody has chosen a value
// for -- the language set in the profile.
//
// A link with filters of its own wins over all of this (DiscoverApp).

import { cleanExtras, genreFor } from './genres';
import { loadPrefs, savePrefs } from './prefs';

const keyOf = (catalog) => (catalog ? `${catalog.baseUrl}::${catalog.id}` : null);

// savedFilters: { genre, extras, unset } as left on the catalog, or null.
// `unset` names the selects the viewer cleared on purpose, which the
// profile's language must not fill in again.
export function savedFilters(catalog) {
    const key = keyOf(catalog);
    const f = key ? loadPrefs().filters?.[key] : null;
    if (!f || typeof f !== 'object') return null;
    return {
        genre: f.genre || null,
        extras: f.extras && typeof f.extras === 'object' ? f.extras : {},
        unset: Array.isArray(f.unset) ? f.unset : [],
    };
}

// rememberFilters keeps what is on screen for the catalog. `cleared` is the
// select the viewer just emptied, if any.
export function rememberFilters(catalog, { genre, extras, cleared = null }) {
    const key = keyOf(catalog);
    if (!key) return;
    const kept = new Set(savedFilters(catalog)?.unset || []);
    if (cleared) kept.add(cleared);
    for (const name of Object.keys(extras || {})) kept.delete(name);
    savePrefs({ filters: { ...(loadPrefs().filters || {}), [key]: { genre: genre || null, extras: extras || {}, unset: [...kept] } } });
}

// startingFilters: the genre and selects to open the catalog with -- what was
// left on it (offered values only), and the profile's language in a language
// select that has no value and was not cleared. `languageName` is the
// profile's language as the addons name it ("English"); '' for none.
export function startingFilters(catalog, languageName = '') {
    const saved = savedFilters(catalog);
    const extras = cleanExtras(catalog, saved?.extras);
    if (languageName) {
        for (const f of catalog?.extraFilters || []) {
            if (f.name.toLowerCase() !== 'language' || f.name in extras) continue;
            if ((saved?.unset || []).includes(f.name) || !f.options.includes(languageName)) continue;
            extras[f.name] = languageName;
        }
    }
    return { genre: genreFor(catalog, saved?.genre), extras };
}
