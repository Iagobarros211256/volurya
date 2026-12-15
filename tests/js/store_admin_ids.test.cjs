'use strict';

// Painel admin: Editar e Excluir precisam usar o id_product devolvido pela API.
// Antes da correção, os botões usavam p.id (inexistente) e chamavam
// /api/products/undefined.

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const root = path.join(__dirname, '..', '..');
const source = fs.readFileSync(path.join(root, 'views/static/js/store-admin.js'), 'utf8');

class FakeElement {
  constructor(tag = 'div') {
    this.tagName = tag;
    this.children = [];
    this.dataset = {};
    this.style = {};
    this.listeners = {};
    this.textContent = '';
    this.value = '';
    this.onclick = null;
    const classes = new Set();
    this.classList = {
      add: (...names) => names.forEach(n => classes.add(n)),
      remove: (...names) => names.forEach(n => classes.delete(n)),
      contains: n => classes.has(n)
    };
  }
  set innerHTML(_) { this.children = []; }
  appendChild(child) { this.children.push(child); return child; }
  addEventListener(type, fn) { (this.listeners[type] ||= []).push(fn); }
  click() { (this.listeners.click || []).forEach(fn => fn()); }
}

function loadAdmin(products, { confirmAnswer = true } = {}) {
  const ids = ['products-list', 'productName', 'productDesc', 'productPrice',
    'productStock', 'saveProductBtn', 'productModal'];
  const elements = Object.fromEntries(ids.map(id => [id, new FakeElement()]));
  const calls = [];
  const toasts = [];

  const context = {
    API_BASE: '/api',
    document: {
      getElementById: id => elements[id] || null,
      createElement: tag => new FakeElement(tag)
    },
    // Não logado: o painel não carrega sozinho, o teste chama loadProducts.
    isLoggedIn: async () => false,
    originalFetch: async () => ({ ok: false }),
    fetch: async (url, options = {}) => {
      calls.push({ url, method: options.method || 'GET' });
      if ((options.method || 'GET') === 'GET') {
        return { ok: true, json: async () => ({ data: products }) };
      }
      return { ok: true, json: async () => ({}) };
    },
    showToast: (message, type) => toasts.push({ message, type }),
    confirm: () => confirmAnswer,
    bootstrap: {
      Modal: class {
        show() {}
        hide() {}
        static getInstance() { return null; }
      }
    }
  };
  vm.runInNewContext(source, context, { filename: 'store-admin.js' });
  return { context, elements, calls, toasts };
}

const flush = () => new Promise(resolve => setImmediate(resolve));

function buttonsOf(elements) {
  const row = elements['products-list'].children[0];
  assert.ok(row, 'nenhum produto renderizado');
  const [editBtn, deleteBtn] = row.children[1].children;
  return { editBtn, deleteBtn };
}

const sample = [{ id_product: 5, name: 'Camiseta de teste', price: 79.9, stock: 2 }];

test('Excluir chama DELETE /api/products/<id_product>', async () => {
  const { context, elements, calls } = loadAdmin(sample);
  await context.loadProducts();
  const { deleteBtn } = buttonsOf(elements);
  assert.equal(deleteBtn.dataset.id, 5);

  deleteBtn.click();
  await flush();

  const del = calls.find(c => c.method === 'DELETE');
  assert.ok(del, 'DELETE não foi chamado');
  assert.equal(del.url, '/api/products/5');
});

test('Editar envia PUT /api/products/<id_product>', async () => {
  const { context, elements, calls } = loadAdmin(sample);
  await context.loadProducts();
  const { editBtn } = buttonsOf(elements);
  assert.equal(editBtn.dataset.id, 5);

  editBtn.click();
  assert.equal(elements.productName.value, 'Camiseta de teste');
  await elements.saveProductBtn.onclick();

  const put = calls.find(c => c.method === 'PUT');
  assert.ok(put, 'PUT não foi chamado');
  assert.equal(put.url, '/api/products/5');
});

test('Editar com sucesso não mostra erro e recarrega a lista', async () => {
  // A página real não tem #productForm: o fluxo de edição não pode depender dele.
  const { context, elements, calls, toasts } = loadAdmin(sample);
  await context.loadProducts();
  buttonsOf(elements).editBtn.click();
  await elements.saveProductBtn.onclick();
  await flush();

  assert.deepEqual(toasts.filter(t => t.type === 'danger'), []);
  assert.equal(calls.filter(c => c.method === 'GET').length, 2, 'lista não foi recarregada');
});

test('produto sem id_product não dispara requisição para /undefined', async () => {
  const { context, elements, calls, toasts } = loadAdmin([{ name: 'Sem id', price: 10, stock: 1 }]);
  await context.loadProducts();
  const { editBtn, deleteBtn } = buttonsOf(elements);

  deleteBtn.click();
  editBtn.click();
  await flush();

  assert.deepEqual(calls.filter(c => c.method !== 'GET'), []);
  assert.ok(calls.every(c => !c.url.includes('undefined')));
  assert.equal(toasts.filter(t => t.type === 'danger').length, 2);
});

test('Excluir cancelado na confirmação não chama a API', async () => {
  const { context, elements, calls } = loadAdmin(sample, { confirmAnswer: false });
  await context.loadProducts();
  buttonsOf(elements).deleteBtn.click();
  await flush();
  assert.equal(calls.filter(c => c.method === 'DELETE').length, 0);
});
