import ansiToHtml from './ansi-to-html.js';

const languages = {
    rb: 'ruby', py: 'python', pl: 'perl', sh: 'bash', js: 'javascript',
    html: 'xml', htm: 'xml', md: 'markdown', yml: 'yaml', cc: 'cpp',
    h: 'cpp', m: 'objectivec', hs: 'haskell', tex: 'latex', erl: 'erlang',
    vbs: 'vbscript', pas: 'delphi', sm: 'smalltalk', coffee: 'coffeescript'
};
const extensions = {javascript: 'js', python: 'py', ruby: 'rb', bash: 'sh', xml: 'xml', markdown: 'md', yaml: 'yaml', cpp: 'cpp'};

export function detectLanguage(text) {
    if (/\x1b\[/.test(text)) return 'ans';
    // Auto-detection is optional and expensive for large logs.
    if (text.length > 100000 || !globalThis.hljs) return 'txt';
    try {
        const language = globalThis.hljs.highlightAuto(text).language;
        return extensions[language] || language || 'txt';
    } catch {
        return 'txt';
    }
}

export function renderDocument(text, extension, code, linenos) {
    const normalized = text.replace(/\r\n?/g, '\n');
    code.textContent = normalized;
    try {
        if (!extension || extension === 'ans') {
            code.innerHTML = ansiToHtml(normalized);
        } else if (extension !== 'txt' && globalThis.hljs?.getLanguage(languages[extension] || extension)) {
            code.innerHTML = globalThis.hljs.highlight(normalized, {language: languages[extension] || extension}).value;
        }
    } catch {
        code.textContent = normalized;
    }
    const count = normalized.split('\n').length;
    document.body.style.setProperty('--line-number-width', `${Math.max(3, String(count).length)}ch`);
    const lines = document.createDocumentFragment();
    for (let i = 1; i <= count; i++) {
        const line = document.createElement('span');
        line.id = `l${i}`;
        line.textContent = i;
        lines.append(line);
    }
    linenos.replaceChildren(lines);
}
