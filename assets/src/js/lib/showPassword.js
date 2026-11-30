// "Show password" checkboxes. A checkbox marked data-show-password turns
// every password field in its form into plain text while it is checked, and
// back when it is not. One listener on the document, so it keeps working on
// forms that arrive with an async page swap.

export function apply(checkbox) {
    const form = checkbox.closest('form');
    if (!form) return;
    const type = checkbox.checked ? 'text' : 'password';
    form.querySelectorAll('input[data-password-field]').forEach((input) => {
        input.type = type;
    });
}

export function install(doc = document) {
    const onChange = (e) => {
        const t = e.target;
        if (t && t.matches && t.matches('input[data-show-password]')) apply(t);
    };
    doc.addEventListener('change', onChange);
    return () => doc.removeEventListener('change', onChange);
}
