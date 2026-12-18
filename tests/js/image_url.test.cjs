'use strict';

// Vitrine e carrinho: só exibem imagens do próprio site ou https absoluto.
// "//host" e variantes que o navegador transforma em "//host" são recusadas.

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const root = path.join(__dirname, '..', '..');
const read = rel => fs.readFileSync(path.join(root, rel), 'utf8');

function loadValidator() {
  const context = {};
  vm.runInNewContext(read('views/static/js/image-url.js'), context, { filename: 'image-url.js' });
  return context.isValidImageUrl;
}

test('aceita caminhos do próprio site e https absoluto', () => {
  const isValid = loadValidator();
  for (const url of [
    '/static/imagens/volurya-camiseta-colapsu-prevenda.webp',
    '/static/imagens/VOLURYA - CENA ROCK-3.jpg',
    'https://imagens.exemplo.invalid/products/123.webp'
  ]) {
    assert.equal(isValid(url), true, url);
  }
});

test('recusa endereços que levam a outro domínio ou que não são texto', () => {
  const isValid = loadValidator();
  for (const url of [
    '//exemplo.invalid/x.png',          // protocolo-relativa
    '/\\exemplo.invalid/x.png',         // barra invertida vira barra
    '\\\\exemplo.invalid/x.png',
    '/\t/exemplo.invalid/x.png',        // TAB é removido pelo navegador
    '/\n/exemplo.invalid/x.png',
    'http://exemplo.invalid/x.png',     // sem TLS
    'javascript:alert(1)',
    'data:image/png;base64,AAAA',
    'https://',
    ' /static/imagens/x.png',
    'static/imagens/x.png',
    '',
    null,
    undefined,
    42
  ]) {
    assert.equal(isValid(url), false, JSON.stringify(url));
  }
});

test('existe uma única definição, carregada antes da vitrine e do carrinho', () => {
  for (const file of ['views/static/js/store.js', 'views/static/js/cart.js']) {
    assert.doesNotMatch(read(file), /function isValidImageUrl/, `${file} não deve ter cópia própria`);
  }
  for (const [template, script] of [['views/templates/store.html', 'store.js'], ['views/templates/cart.html', 'cart.js']]) {
    const html = read(template);
    const shared = html.indexOf('/static/js/image-url.js');
    const page = html.indexOf(`/static/js/${script}`);
    assert.ok(shared !== -1, `${template} não carrega image-url.js`);
    assert.ok(shared < page, `${template} carrega image-url.js depois de ${script}`);
  }
});
