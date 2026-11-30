// The "back to top" button, bottom right (templates/layouts/main.html). It
// appears once the page has been scrolled a screenful or so and takes the
// reader back to the top, smoothly unless they asked for less motion.

export const SHOW_AFTER = 400;

export function shouldShow(scrollY, threshold = SHOW_AFTER) {
    return scrollY > threshold;
}

export function install(doc = document, win = window) {
    const button = doc.getElementById('back-to-top');
    if (!button) return () => {};
    const update = () => {
        const show = shouldShow(win.scrollY || doc.documentElement.scrollTop || 0);
        button.classList.toggle('is-visible', show);
        button.tabIndex = show ? 0 : -1;
    };
    const onClick = () => {
        const calm = win.matchMedia && win.matchMedia('(prefers-reduced-motion: reduce)').matches;
        win.scrollTo({ top: 0, behavior: calm ? 'auto' : 'smooth' });
    };
    win.addEventListener('scroll', update, { passive: true });
    button.addEventListener('click', onClick);
    update();
    return () => {
        win.removeEventListener('scroll', update);
        button.removeEventListener('click', onClick);
    };
}
