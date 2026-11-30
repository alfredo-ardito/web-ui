// Theatre dimming: while a film plays, the page around the player goes dark
// unless the pointer is over the player (html.wt-dimmed, player.css). Only for
// a mouse -- a touch screen has no "pointer away" -- and only for a video's
// stage, never an audio card. install() returns its undo.

export function install(doc = document, win = window) {
    const html = doc.documentElement;
    const fine = win.matchMedia && win.matchMedia('(hover: hover) and (pointer: fine)').matches;
    if (!fine) return () => {};
    const over = (target) => !!(target && target.closest && target.closest('.wt-player-stage'));
    // The film's stage only: an audio card is not dimmed around, and the check
    // is made at each move since the stage's class can land after play starts.
    const set = (dim) => html.classList.toggle('wt-dimmed', dim && !!doc.querySelector('.wt-player--video'));
    const onMove = (e) => set(!over(e.target));
    const onLeave = () => set(true);
    const onEnter = (e) => set(!over(e.target));
    doc.addEventListener('pointermove', onMove, { passive: true });
    html.addEventListener('mouseleave', onLeave);
    html.addEventListener('mouseenter', onEnter);
    // Starts dimmed unless the pointer is known to be on the player: the
    // first move corrects it within a frame.
    let hovered = false;
    try { hovered = !!doc.querySelector('.wt-player-stage:hover'); } catch (e) { /* no :hover */ }
    set(!hovered);
    return () => {
        doc.removeEventListener('pointermove', onMove);
        html.removeEventListener('mouseleave', onLeave);
        html.removeEventListener('mouseenter', onEnter);
        html.classList.remove('wt-dimmed');
    };
}
