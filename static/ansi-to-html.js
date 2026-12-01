// Original From https://github.com/rburns/ansi-to-html/blob/master/lib/ansi_to_html.js

const defaults = {
    fg: '#FFF', colors: getDefaultColors()
};

function getDefaultColors() {
    const colors = {
        0: '#999', // no, NOT BLACK
        1: '#ff5252',
        2: '#5F5',
        3: '#ffeb00',
        4: '#4242da',
        5: '#ff84ff',
        6: '#92ffff',
        7: '#AAA',
        8: '#777',
        9: '#F55',
        10: '#3bfd3b',
        11: '#ffff0b',
        12: '#55F',
        13: '#F5F',
        14: '#5FF',
        15: '#FFF'
    };

    range(0, 5).forEach(red => {
        range(0, 5).forEach(green => {
            range(0, 5).forEach(blue => setStyleColor(red, green, blue, colors));
        });
    });

    range(0, 23).forEach(function (gray) {
        const c = gray + 232;
        const l = toHexString(gray * 10 + 8);

        colors[c] = '#' + l + l + l;
    });

    return colors;
}

/**
 * @param {number} red
 * @param {number} green
 * @param {number} blue
 * @param {object} colors
 */
function setStyleColor(red, green, blue, colors) {
    const c = 16 + (red * 36) + (green * 6) + blue;
    const r = red > 0 ? red * 40 + 55 : 0;
    const g = green > 0 ? green * 40 + 55 : 0;
    const b = blue > 0 ? blue * 40 + 55 : 0;

    colors[c] = toColorHexString([r, g, b]);
}

/**
 * Converts from a number like 15 to a hex string like 'F'
 * @param {number} num
 * @returns {string}
 */
function toHexString(num) {
    let str = num.toString(16);

    while (str.length < 2) {
        str = '0' + str;
    }

    return str;
}

/**
 * Converts from an array of numbers like [15, 15, 15] to a hex string like 'FFF'
 * @returns {string}
 * @param {number[]} ref
 */
function toColorHexString(ref) {
    const results = [];

    for (const r of ref) {
        results.push(toHexString(r));
    }

    return '#' + results.join('');
}

/**
 * @param {Array} stack
 * @param {string} token
 * @param {*} data
 * @param {object} options
 */
function generateOutput(stack, token, data, options) {
    let result;

    if (token === 'text') {
        result = pushText(data);
    } else if (token === 'display') {
        result = handleDisplay(stack, data, options);
    } else if (token === 'xterm256Foreground') {
        result = pushForegroundColor(stack, options.colors[data]);
    } else if (token === 'xterm256Background') {
        result = pushBackgroundColor(stack, options.colors[data]);
    } else if (token === 'rgb') {
        result = handleRgb(stack, data);
    }

    return result;
}

/**
 * @param {Array} stack
 * @param {string} data
 * @returns {*}
 */
function handleRgb(stack, data) {
    data = data.substring(2).slice(0, -1);
    const operation = +data.slice(0, 2);

    const color = data.substring(5).split(';');
    const rgb = color.map(function (value) {
        return Number(value).toString(16).padStart(2, '0').slice(-2);
    }).join('');

    return pushStyle(stack, (operation === 38 ? 'color:#' : 'background-color:#') + rgb);
}

/**
 * @param {Array} stack
 * @param {number} code
 * @param {object} options
 * @returns {*}
 */
function handleDisplay(stack, code, options) {
    code = parseInt(code, 10);

    const codeMap = {
        0: () => stack.length && resetStyles(stack),
        1: () => pushTag(stack, 'b'), // bold
        3: () => pushTag(stack, 'i'),
        4: () => pushTag(stack, 'u'),
        9: () => pushTag(stack, 's'),
        22: () => pushStyle(stack, 'font-weight:normal;text-decoration:none;font-style:normal'),
        23: () => closeTag(stack, 'i'),
        24: () => closeTag(stack, 'u'),
        39: () => pushForegroundColor(stack, options.fg),
        53: () => pushStyle(stack, 'text-decoration:overline')
    };

    // Standard background colors stay disabled to preserve the paste theme.
    let result;
    if (codeMap[code]) {
        result = codeMap[code]();

    } else if (29 < code && code < 38) {
        result = pushForegroundColor(stack, options.colors[code - 30]);
    } else if ((89 < code && code < 98)) {
        result = pushForegroundColor(stack, options.colors[8 + (code - 90)]);
    }

    return result;
}

/**
 * Clear all the styles
 * @returns {string}
 */
function resetStyles(stack) {
    const stackClone = stack.slice(0);

    stack.length = 0;

    return stackClone.reverse().map(function (tag) {
        return '</' + tag + '>';
    }).join('');
}

/**
 * Creates an array of numbers ranging from low to high
 * @param {number} low
 * @param {number} high
 * @returns {Array}
 * @example range(3, 7); // creates [3, 4, 5, 6, 7]
 */
function range(low, high) {
    const results = [];

    for (let j = low; j <= high; j++) {
        results.push(j);
    }

    return results;
}


/**
 * @param {string} text
 * @returns {string}
 */
function pushText(text) {
    return text
        .replace(/&/g, '&amp;')
        .replace(/>/g, '&gt;')
        .replace(/</g, '&lt;')
        .replace(/"/g, '&quot;');
}

/**
 * @param {Array} stack
 * @param {string} tag
 * @param {string} [style='']
 * @returns {string}
 */
function pushTag(stack, tag, style) {
    if (!style) {
        style = '';
    }

    stack.push(tag);

    return `<${tag}${style ? ` style="${style}"` : ''}>`;
}

/**
 * @param {Array} stack
 * @param {string} style
 * @returns {string}
 */
function pushStyle(stack, style) {
    return pushTag(stack, 'span', style);
}

function pushForegroundColor(stack, color) {
    return pushTag(stack, 'span', 'color:' + color);
}

function pushBackgroundColor(stack, color) {
    return pushTag(stack, 'span', 'background-color:' + color);
}

/**
 * @param {Array} stack
 * @param {string} style
 * @returns {string}
 */
function closeTag(stack, style) {
    let last;

    if (stack.slice(-1)[0] === style) {
        last = stack.pop();
    }

    if (last) {
        return '</' + style + '>';
    }
}

/**
 * @param {string} text
 * @param {function} callback
 * @returns {Array}
 */
function tokenize(text, callback) {
    let ansiMatch = false;
    const ansiHandler = 3;

    function remove() {
        return '';
    }

    function removeXterm256Foreground(_match, g1) {
        callback('xterm256Foreground', g1);
        return '';
    }

    function removeXterm256Background(_match, g1) {
        callback('xterm256Background', g1);
        return '';
    }

    function newline(m) {
        callback('text', m);

        return '';
    }

    function ansiMess(_match, g1) {
        ansiMatch = true;
        if (g1.trim().length === 0) {
            g1 = '0';
        }

        g1 = g1.replace(/;$/, '').split(';');

        for (const g of g1) {
            callback('display', g);
        }

        return '';
    }

    function realText(m) {
        callback('text', m);

        return '';
    }

    function rgb(m) {
        callback('rgb', m);

        return '';
    }

    /* eslint no-control-regex:0 */
    const tokens = [{
        pattern: /^\x08+/, sub: remove
    }, {
        pattern: /^\x1b\[[012]?K/, sub: remove
    }, {
        pattern: /^\x1b\[\(B/, sub: remove
    }, {
        pattern: /^\x1b\[[34]8;2;\d+;\d+;\d+m/, sub: rgb
    }, {
        pattern: /^\x1b\[38;5;(\d+)m/, sub: removeXterm256Foreground
    }, {
        pattern: /^\x1b\[48;5;(\d+)m/, sub: removeXterm256Background
    }, {
        pattern: /^\n/, sub: newline
    }, {
        pattern: /^\r+\n/, sub: newline
    }, {
        pattern: /^\r/, sub: newline
    }, {
        pattern: /^\x1b\[((?:\d{1,3};?)+|)m/, sub: ansiMess
    }, {
        // CSI n J
        // ED - Erase in Display Clears part of the screen.
        // If n is 0 (or missing), clear from cursor to end of screen.
        // If n is 1, clear from cursor to beginning of the screen.
        // If n is 2, clear entire screen (and moves cursor to upper left on DOS ANSI.SYS).
        // If n is 3, clear entire screen and delete all lines saved in the scrollback buffer
        //   (this feature was added for xterm and is supported by other terminal applications).
        pattern: /^\x1b\[\d?J/, sub: remove
    }, {
        // CSI n ; m f
        // HVP - Horizontal Vertical Position Same as CUP
        pattern: /^\x1b\[\d{0,3};\d{0,3}f/, sub: remove
    }, {
        // catch-all for CSI sequences?
        pattern: /^\x1b\[?[\d;]{0,3}/, sub: remove
    }, {
        /**
         * extracts real text - not containing:
         * - `\x1b' - ESC - escape (Ascii 27)
         * - '\x08' - BS - backspace (Ascii 8)
         * - `\n` - Newline - linefeed (LF) (ascii 10)
         * - `\r` - Windows Carriage Return (CR)
         */
        pattern: /^(([^\x1b\x08\r\n])+)/, sub: realText
    }];

    function process(handler, i) {
        if (i > ansiHandler && ansiMatch) {
            return;
        }

        ansiMatch = false;

        text = text.replace(handler.pattern, handler.sub);
    }

    const results1 = [];
    let {length} = text;

    outer:
        while (length > 0) {
            for (let i = 0, o = 0, len = tokens.length; o < len; i = ++o) {
                const handler = tokens[i];
                process(handler, i);

                if (text.length !== length) {
                    // We matched a token and removed it from the text. We need to
                    // start matching *all* tokens against the new text.
                    length = text.length;
                    continue outer;
                }
            }

            if (text.length === length) {
                break;
            }
            results1.push(0);

            length = text.length;
        }

    return results1;
}

export default function ansiToHtml(text) {
    const stack = [];
    const output = [];
    tokenize(text, (token, data) => {
        const fragment = generateOutput(stack, token, data, defaults);
        if (fragment) output.push(fragment);
    });
    if (stack.length) output.push(resetStyles(stack));
    return output.join('');
}
