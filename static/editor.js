export function setupEditor(editor) {
    let undo = [], redo = [];
    const snapshot = () => ({value: editor.value, selection: [editor.selectionStart, editor.selectionEnd], scroll: [editor.scrollLeft, editor.scrollTop]});
    let current = snapshot();

    function record() {
        const next = snapshot();
        if (current.value !== next.value) {
            let start = 0, beforeEnd = current.value.length, afterEnd = next.value.length;
            while (start < beforeEnd && start < afterEnd && current.value[start] === next.value[start]) start++;
            while (beforeEnd > start && afterEnd > start && current.value[beforeEnd - 1] === next.value[afterEnd - 1]) {
                beforeEnd--;
                afterEnd--;
            }
            // Store changed ranges, not full copies of potentially large pastes.
            undo.push({start, before: current.value.slice(start, beforeEnd), after: next.value.slice(start, afterEnd), selection: current.selection, nextSelection: next.selection});
            if (undo.length > 100) undo.shift();
            redo = [];
        }
        current = next;
    }

    function restore(forward) {
        if (editor.readOnly) return;
        const entry = (forward ? redo : undo).pop();
        if (!entry) return;
        const [text, replaced, selection] = forward
            ? [entry.after, entry.before, entry.nextSelection]
            : [entry.before, entry.after, entry.selection];
        const {scrollLeft, scrollTop} = editor;
        editor.setRangeText(text, entry.start, entry.start + replaced.length, 'end');
        editor.setSelectionRange(...selection);
        editor.scrollLeft = scrollLeft;
        editor.scrollTop = scrollTop;
        (forward ? undo : redo).push(entry);
        current = snapshot();
        editor.dispatchEvent(new Event('input', {bubbles: true}));
    }

    editor.addEventListener('beforeinput', event => {
        if (event.inputType === 'historyUndo' || event.inputType === 'historyRedo') {
            event.preventDefault();
            restore(event.inputType === 'historyRedo');
        } else {
            current = snapshot();
        }
    });
    editor.addEventListener('input', record);
    editor.addEventListener('keydown', event => {
        if (event.isComposing || event.altKey || editor.readOnly) return;
        const key = event.key.toLowerCase();
        if ((event.ctrlKey || event.metaKey) && (key === 'z' || key === 'y')) {
            event.preventDefault();
            restore(key === 'y' || event.shiftKey);
            return;
        }
        if (event.key !== 'Tab' || event.ctrlKey || event.metaKey) return;
        event.preventDefault();
        current = snapshot();
        const {value, selection: [start, end], scroll: [left, top]} = current;
        let from = start, to = end, replacement = '  ', selection;
        if (event.shiftKey || value.slice(start, end).includes('\n')) {
            from = start === 0 ? 0 : value.lastIndexOf('\n', start - 1) + 1;
            if (event.shiftKey && start === end) {
                const lineEnd = value.indexOf('\n', end);
                to = lineEnd === -1 ? value.length : lineEnd;
            }
            const selected = value.slice(from, to);
            const trailingNewline = selected.endsWith('\n');
            const lines = (trailingNewline ? selected.slice(0, -1) : selected).split('\n');
            replacement = lines.map(line => event.shiftKey ? line.replace(/^( {1,2}|\t)/, '') : `  ${line}`).join('\n');
            if (trailingNewline) replacement += '\n';
            const firstDelta = replacement.split('\n')[0].length - lines[0].length;
            const selectionStart = Math.max(from, start + firstDelta);
            selection = [selectionStart, Math.max(selectionStart, end + replacement.length - selected.length)];
        }
        editor.setRangeText(replacement, from, to, 'end');
        if (selection) editor.setSelectionRange(...selection);
        editor.scrollLeft = left;
        editor.scrollTop = top;
        editor.dispatchEvent(new Event('input', {bubbles: true}));
    });

    return function reset() {
        undo = [];
        redo = [];
        current = snapshot();
    };
}
