'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const root = path.join(__dirname, '..', '..');
const source = fs.readFileSync(path.join(root, 'views/static/js/store.js'), 'utf8');
const template = fs.readFileSync(path.join(root, 'views/templates/store.html'), 'utf8');

function element(initialClasses = []) {
  const classes = new Set(initialClasses);
  return {
    dataset: {},
    innerHTML: '',
    textContent: '',
    href: '',
    style: {},
    classList: {
      add(name) { classes.add(name); },
      remove(name) { classes.delete(name); },
      contains(name) { return classes.has(name); }
    },
    appendChild() {}
  };
}

async function renderEmptyStore(salesMode, salesWhatsappUrl) {
  const elements = {
    'store-items': element(),
    'loading': element(),
    'no-products': element(['d-none']),
    'store-empty-description': element(),
    'store-whatsapp-contact': element(['d-none'])
  };
  elements['store-items'].dataset.salesMode = salesMode;
  elements['store-items'].dataset.salesWhatsappUrl = salesWhatsappUrl;
  elements['store-items'].dataset.cartAvailable = 'false';
  elements['store-empty-description'].textContent = 'O catálogo está vazio. Volte em breve.';

  let ready;
  const document = {
    addEventListener(event, callback) {
      assert.equal(event, 'DOMContentLoaded');
      ready = callback;
    },
    getElementById(id) {
      assert.ok(elements[id], `Elemento desconhecido: ${id}`);
      return elements[id];
    }
  };

  vm.runInNewContext(source, {
    document,
    fetch: async () => ({ ok: true, json: async () => ({ data: [] }) })
  }, { filename: 'store.js' });

  await ready();
  return elements;
}

test('o template mantém o CTA oculto antes de confirmar a configuração', () => {
  assert.match(template, /id="store-empty-description"/);
  assert.match(template, /id="store-whatsapp-contact"[^>]*\bd-none\b/);
});

test('catálogo vazio em modo WhatsApp mostra link com mensagem sem preços fictícios', async () => {
  const elements = await renderEmptyStore('whatsapp', 'https://wa.me/558581842950');
  const contact = elements['store-whatsapp-contact'];

  assert.equal(elements['no-products'].classList.contains('d-none'), false);
  assert.equal(contact.classList.contains('d-none'), false);
  const url = new URL(contact.href);
  assert.equal(url.origin + url.pathname, 'https://wa.me/558581842950');
  const message = url.searchParams.get('text');
  assert.match(message, /Volurya/);
  assert.match(message, /tamanhos, preços e disponibilidade/);
  assert.doesNotMatch(message, /R\$\s*\d/);
  assert.equal(elements.loading.style.display, 'none');
});

test('modo não configurado mantém o contato oculto', async () => {
  const elements = await renderEmptyStore('', '');
  const contact = elements['store-whatsapp-contact'];

  assert.equal(contact.classList.contains('d-none'), true);
  assert.equal(contact.href, '');
  assert.equal(elements['no-products'].classList.contains('d-none'), false);
  assert.equal(elements['store-empty-description'].textContent, 'O catálogo está vazio. Volte em breve.');
});

test('URL não confiável nunca aparece como link de contato', async () => {
  const elements = await renderEmptyStore('whatsapp', 'https://example.com/enganoso');
  assert.equal(elements['store-whatsapp-contact'].classList.contains('d-none'), true);
  assert.equal(elements['store-whatsapp-contact'].href, '');
});
