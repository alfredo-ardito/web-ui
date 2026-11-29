const LS_KEY = 'discover-prefs';

export function loadPrefs() {
    try { return JSON.parse(localStorage.getItem(LS_KEY)) || {}; }
    catch { return {}; }
}

export function savePrefs(patch) {
    try {
        localStorage.setItem(LS_KEY, JSON.stringify({ ...loadPrefs(), ...patch }));
    } catch {}
}

// The catalog last chosen under each type ({ movie: { baseUrl, id }, ... }),
// so going back to a type reopens the catalog left there, not the first one.
export function rememberCatalog(type, catalog) {
    if (!type || !catalog) return;
    savePrefs({ catalogs: { ...loadPrefs().catalogs, [type]: { baseUrl: catalog.baseUrl, id: catalog.id } } });
}

// rememberedCatalog is the one of `candidates` (the type's catalogs) that was
// last chosen under `type`, or null when none was or it is gone.
export function rememberedCatalog(type, candidates) {
    const saved = (loadPrefs().catalogs || {})[type];
    if (!saved) return null;
    return candidates.find(c => c.baseUrl === saved.baseUrl && c.id === saved.id) || null;
}

export function getViewMode() {
    const v = loadPrefs().viewMode;
    return v === 'calendar' ? 'calendar' : 'grid';
}
