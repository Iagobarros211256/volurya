'use strict';

// Mascote do site: clique troca a fala do balão, sem nunca injetar HTML.

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const root = path.join(__dirname, '..', '..');
const source = fs.readFileSync(path.join(root, 'views/static/js/mascote.js'), 'utf8');

class FakeElement {
  constructor() {
    this.dataset = {};
    this.listeners = {};
    this.textContent = '';
    this.offsetWidth = 0;
    const classes = new Set();
    this.classList = {
      add: n => classes.add(n),
      remove: n => classes.delete(n),
      contains: n => classes.has(n)
    };
    this.children = {};
  }
  set innerHTML(_) { throw new Error('mascote.js não pode usar innerHTML'); }
  addEventListener(type, fn) { (this.listeners[type] ||= []).push(fn); }
  querySelector(sel) { return this.children[sel] || null; }
  click() { (this.listeners.click || []).forEach(fn => fn()); }
}

function mascote({ falas, inicial }) {
  const raiz = new FakeElement();
  const balao = new FakeElement();
  const botao = new FakeElement();
  raiz.dataset.falas = falas;
  balao.textContent = inicial;
  raiz.children['[data-mascote-balao]'] = balao;
  raiz.children['[data-mascote-botao]'] = botao;
  vm.runInNewContext(source, {
    document: { querySelectorAll: sel => (sel === '[data-mascote]' ? [raiz] : []) }
  }, { filename: 'mascote.js' });
  return { raiz, balao, botao };
}

test('clique percorre as falas em ordem e volta à primeira', () => {
  const { raiz, balao, botao } = mascote({
    falas: JSON.stringify(['Um.', 'Dois.', 'Três.']),
    inicial: 'Um.'
  });
  const vistas = [];
  for (let i = 0; i < 4; i++) {
    botao.click();
    vistas.push(balao.textContent);
  }
  assert.deepEqual(vistas, ['Dois.', 'Três.', 'Um.', 'Dois.']);
  assert.equal(raiz.classList.contains('vol-mascote--reage'), true);
});

test('fala com marcação aparece como texto, não como HTML', () => {
  const { balao, botao } = mascote({
    falas: JSON.stringify(['Oi.', '<img src=x onerror=alert(1)>']),
    inicial: 'Oi.'
  });
  botao.click();
  assert.equal(balao.textContent, '<img src=x onerror=alert(1)>');
});

test('JSON inválido, lista com uma fala só ou itens vazios não quebram a página', () => {
  for (const falas of ['{quebrado', '["Só esta."]', '[]', '"texto"', '[1, null, "  "]', undefined]) {
    const { balao, botao } = mascote({ falas, inicial: 'Fala do HTML.' });
    assert.equal((botao.listeners.click || []).length, 0, String(falas));
    assert.equal(balao.textContent, 'Fala do HTML.');
  }
});

const PAGINAS = ['views/templates/index.html', 'views/templates/about.html', 'views/templates/store.html', 'views/templates/404.html'];

test('cada página tem a mascote com um instrumento diferente e a fala inicial dentro da lista', () => {
  const instrumentos = new Set();
  for (const page of PAGINAS) {
    const html = fs.readFileSync(path.join(root, page), 'utf8');
    assert.match(html, /\/static\/css\/mascote\.css/, `${page} sem mascote.css`);
    assert.match(html, /\/static\/js\/mascote\.js/, `${page} sem mascote.js`);
    const fig = html.match(/<figure class="vol-mascote[^"]*" data-mascote data-falas='([^']+)'>([\s\S]*?)<\/figure>/);
    assert.ok(fig, `${page} sem a figura da mascote`);
    const falas = JSON.parse(fig[1]);
    const inicial = fig[2].match(/data-mascote-balao[^>]*>([^<]+)</)[1].trim();
    assert.ok(falas.length >= 2, `${page}: falas insuficientes`);
    assert.equal(falas[0], inicial, `${page}: a fala inicial precisa ser a primeira da lista`);
    instrumentos.add(fig[2].match(/mascote-([a-z]+)\.webp/)[1]);
  }
  assert.equal(instrumentos.size, PAGINAS.length, 'cada página deve ter um instrumento diferente');
});

test('loja: a mascote só aparece com a loja vazia e não fala de produto, preço nem estoque', () => {
  const html = fs.readFileSync(path.join(root, 'views/templates/store.html'), 'utf8');
  const vazio = html.match(/<div id="no-products"[^>]*>([\s\S]*?)<h3>/);
  assert.ok(vazio, 'caixa de loja vazia não encontrada');
  assert.match(vazio[1], /data-mascote /, 'a mascote da loja deve ficar dentro de #no-products');
  const falas = JSON.parse(html.match(/data-falas='([^']+)'/)[1]);
  for (const fala of falas) {
    assert.doesNotMatch(fala, /R\$|\d|preço|estoque|tamanho|camiseta|disponív/i, `fala com informação comercial: ${fala}`);
  }
  assert.ok(html.indexOf('/static/js/mascote.js') > html.indexOf('/static/js/store.js'), 'mascote.js depois de store.js');
});
