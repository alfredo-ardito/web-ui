import { t } from './i18n';

// The player's buffering label (docs/player.md "Buffering label"): the plain
// "Buffering" pill, where the spinner was.

function Spinner() {
    return (
        <svg class="wt-buffering-spin" viewBox="0 0 24 24" fill="none" aria-hidden="true">
            <circle cx="12" cy="12" r="9" stroke="currentColor" stroke-opacity=".25" stroke-width="3" />
            <path d="M21 12a9 9 0 0 0-9-9" stroke="currentColor" stroke-width="3" stroke-linecap="round" />
        </svg>
    );
}

// A status line the picture takes the clicks through, as it did through the
// spinner. Not a live region itself: the player says it (Player.jsx
// data-buffering-live).
export function BufferingPill() {
    return (
        <span class="wt-buffering-pill">
            <Spinner />
            {t('player.buffering')}
        </span>
    );
}
