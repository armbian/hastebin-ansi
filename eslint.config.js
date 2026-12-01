import js from '@eslint/js';
import globals from 'globals';

export default [
    {ignores: ['node_modules/**']},
    js.configs.recommended,
    {
        languageOptions: {ecmaVersion: 'latest', sourceType: 'module'},
        rules: {
            eqeqeq: 'error',
            'no-var': 'error',
            'prefer-const': 'error',
            'no-unused-vars': ['error', {args: 'all', argsIgnorePattern: '^_'}],
            'no-restricted-properties': ['error',
                ...['execCommand', 'substr', 'trimLeft', 'trimRight', 'keyCode', 'which'].map(property => ({
                    property, message: 'Use the current standard API instead of this deprecated API.'
                }))
            ]
        }
    },
    {files: ['static/*.js'], languageOptions: {globals: globals.browser}},
    {files: ['*.js'], languageOptions: {globals: globals.node}},
    {
        files: ['static/ansi-to-html.js', 'static/renderer.js'],
        // ANSI rendering intentionally matches terminal control characters.
        rules: {'no-control-regex': 'off'}
    }
];
