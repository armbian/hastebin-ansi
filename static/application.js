import {getConfig, loadDocument, saveDocument} from './api.js';
import {detectLanguage, renderDocument} from './renderer.js';
import {setupEditor} from './editor.js';

const editor = document.querySelector('textarea');
const resetEditor = setupEditor(editor);
const box = document.querySelector('#box');
const code = box.querySelector('code');
const linenos = document.querySelector('#linenos');
const toolbar = document.querySelector('#key');
const toggle = document.querySelector('#menu-toggle');
const expiry = document.querySelector('#delete-after');
const buttons = [...document.querySelectorAll('[data-action]')];
const mobile = matchMedia('(max-width: 720px)');
let mode = 'editing';
let current = null;
let pendingLoad = null;
let revision = 0;
let expiryEnabled = false;
let collapsed = false;

function notify(message, error = true) {
    const item = document.createElement('li');
    item.className = error ? 'error' : 'info';
    item.textContent = message;
    document.querySelector('#messages').prepend(item);
    setTimeout(() => item.remove(), error ? 8000 : 4000);
}

function updateControls() {
    const available = {
        new: mode !== 'saving',
        save: mode === 'editing' && editor.value.trim() !== '',
        duplicate: mode === 'viewing',
        raw: mode === 'viewing'
    };
    for (const button of buttons) {
        button.disabled = !available[button.dataset.action];
        button.classList.toggle('enabled', !button.disabled);
    }
    editor.readOnly = mode === 'saving';
    expiry.disabled = !expiryEnabled || mode === 'saving';
    box.setAttribute('aria-busy', String(mode === 'loading'));
    editor.setAttribute('aria-busy', String(mode === 'saving'));
    document.querySelector('#status').textContent = mode === 'loading' ? 'Loading document…' : mode === 'saving' ? 'Saving document…' : '';
}

function cancelLoad() {
    revision++;
    pendingLoad?.abort();
    pendingLoad = null;
}

function newDocument(text = '', push = true) {
    cancelLoad();
    current = null;
    mode = 'editing';
    if (push && location.pathname !== '/') history.pushState(null, '', '/');
    document.title = 'hastebin';
    box.hidden = true;
    code.textContent = '';
    editor.hidden = false;
    editor.value = text;
    resetEditor();
    linenos.textContent = '>';
    document.body.style.removeProperty('--line-number-width');
    updateControls();
    editor.focus({preventScroll: true});
    window.scrollTo(0, 0);
}

function showDocument(text, key, extension) {
    current = {text, key, extension};
    renderDocument(text, extension, code, linenos);
    mode = 'viewing';
    document.title = `hastebin - ${key}`;
    editor.hidden = true;
    editor.value = '';
    resetEditor();
    box.hidden = false;
    updateControls();
    box.focus({preventScroll: true});
    const line = /^#l\d+$/.test(location.hash) && document.getElementById(location.hash.slice(1));
    if (line) line.scrollIntoView({block: 'center'});
    else window.scrollTo(0, 0);
}

async function navigate() {
    if (location.pathname === '/') return newDocument('', false);
    cancelLoad();
    const requestRevision = revision;
    const [key, extension] = location.pathname.slice(1).split('.', 2);
    pendingLoad = new AbortController();
    mode = 'loading';
    current = null;
    editor.hidden = true;
    box.hidden = false;
    code.textContent = '';
    linenos.replaceChildren();
    updateControls();
    try {
        const text = await loadDocument(key, pendingLoad.signal);
        if (requestRevision === revision) showDocument(text, key, extension?.toLowerCase());
    } catch (error) {
        if (requestRevision !== revision || error.name === 'AbortError') return;
        mode = 'error';
        notify(error.message);
        updateControls();
    }
}

async function save() {
    mode = 'saving';
    updateControls();
    const requestRevision = revision;
    const text = editor.value;
    try {
        const key = await saveDocument(text, expiryEnabled ? expiry.value : 'never');
        if (requestRevision !== revision) return;
        const extension = detectLanguage(text);
        history.pushState(null, '', `/${key}.${extension}`);
        showDocument(text, key, extension);
    } catch (error) {
        if (requestRevision !== revision) return;
        mode = 'editing';
        notify(error.message);
        updateControls();
    }
}

function act(action) {
    const button = buttons.find(button => button.dataset.action === action);
    if (!button || button.disabled) return;
    if (action === 'new') newDocument();
    if (action === 'save') void save();
    if (action === 'duplicate') newDocument(current.text);
    if (action === 'raw') location.assign(`/raw/${encodeURIComponent(current.key)}`);
}

function updateToolbar() {
    const hidden = mobile.matches && collapsed;
    toolbar.classList.toggle('is-collapsed', hidden);
    toolbar.inert = hidden;
    document.body.classList.toggle('toolbar-collapsed', hidden);
    toggle.setAttribute('aria-expanded', String(!hidden));
    toggle.setAttribute('aria-label', hidden ? 'Show paste controls' : 'Hide paste controls');
}

for (const button of buttons) button.addEventListener('click', () => act(button.dataset.action));
editor.addEventListener('input', updateControls);
toggle.addEventListener('click', () => {
    collapsed = !collapsed;
    updateToolbar();
});
mobile.addEventListener('change', updateToolbar);
window.addEventListener('popstate', navigate);
document.addEventListener('keydown', event => {
    if (event.isComposing || event.altKey) return;
    if (event.key === 'Escape' && mobile.matches) {
        collapsed = true;
        updateToolbar();
        toggle.focus({preventScroll: true});
    }
    if (!(event.ctrlKey || event.metaKey)) return;
    const key = event.key.toLowerCase();
    const action = event.shiftKey ? (key === 'r' ? 'raw' : null) : {s: 'save', n: 'new', d: 'duplicate'}[key];
    if (action) {
        event.preventDefault();
        act(action);
    }
});


function start() {
    updateToolbar();
    void getConfig().then(config => {
        expiryEnabled = config.delete_after_enabled === true;
        document.querySelector('#delete-after-control').hidden = !expiryEnabled;
        updateControls();
    }).catch(() => notify('Unable to load paste settings. New pastes will not expire.'));
    void navigate();
}

document.querySelector('#highlighter').addEventListener('load', () => {
    if (mode === 'viewing') renderDocument(current.text, current.extension, code, linenos);
});
start();
