'use strict';

// A página 404 usa fundo escuro (bg-dark) sem o tema escuro do Bootstrap.
// Nesse caso, text-muted pinta o texto quase da cor do fundo e ele some.

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

const html = fs.readFileSync(path.join(__dirname, '..', '..', 'views/templates/404.html'), 'utf8');

test('404: a frase da página fica visível no fundo escuro', () => {
  assert.match(html, /<body class="[^"]*\bbg-dark\b/, 'a página deixou de ter fundo escuro; revise este teste');
  assert.doesNotMatch(html, /\btext-muted\b/, 'text-muted fica invisível sobre bg-dark no Bootstrap 5.3');
  assert.match(html, /<p class="[^"]*\btext-white-50\b[^"]*">\s*Essa página foi para o mosh pit e não voltou\./);
});
