'use strict';

// Painel admin: criação de produto normal e de pré-venda pelo modal.
// As regras do cliente espelham usecase/product_create_validation.go;
// o backend continua sendo a validação que vale.

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const root = path.join(__dirname, '..', '..');
const source = fs.readFileSync(path.join(root, 'views/static/js/store-admin.js'), 'utf8');

class FakeElement {
  constructor(tag = 'div', classes = []) {
    this.tagName = tag;
    this.children = [];
    this.dataset = {};
    this.style = {};
    this.attributes = {};
    this.listeners = {};
    this.textContent = '';
    this.value = '';
    this.onclick = null;
    this.disabled = false;
    const set = new Set(classes);
    this.classList = {
      add: (...names) => names.forEach(n => set.add(n)),
      remove: (...names) => names.forEach(n => set.delete(n)),
      contains: n => set.has(n)
    };
  }
  set innerHTML(_) { this.children = []; }
  appendChild(child) { this.children.push(child); return child; }
  setAttribute(name, value) { this.attributes[name] = String(value); }
  addEventListener(type, fn) { (this.listeners[type] ||= []).push(fn); }
  dispatch(type) { (this.listeners[type] || []).forEach(fn => fn({ target: this })); }
  click() { this.dispatch('click'); }
  type(text) { this.value = text; this.dispatch('input'); }
}

function loadAdmin({ products = [] } = {}) {
  const ids = ['products-list', 'productModal', 'productModalLabel', 'saveProductBtn',
    'productName', 'productDesc', 'productSalesType', 'productImage', 'productPrice',
    'productStock', 'salesTypeGroup', 'imageGroup', 'priceGroup', 'stockGroup',
    'variantsList', 'addVariantBtn'];
  const elements = Object.fromEntries(ids.map(id => [id, new FakeElement()]));
  elements.variantsSection = new FakeElement('div', ['d-none']);
  elements.productSalesType.value = 'standard';

  const calls = [];
  const toasts = [];
  const context = {
    API_BASE: '/api',
    document: {
      getElementById: id => elements[id] || null,
      createElement: tag => new FakeElement(tag)
    },
    isLoggedIn: async () => false,
    originalFetch: async () => ({ ok: false }),
    fetch: async (url, options = {}) => {
      const method = options.method || 'GET';
      calls.push({ url, method, body: options.body ? JSON.parse(options.body) : null });
      if (method === 'GET') return { ok: true, json: async () => ({ data: products }) };
      return { ok: true, json: async () => ({}) };
    },
    showToast: (message, type) => toasts.push({ message, type }),
    confirm: () => true,
    bootstrap: {
      Modal: class {
        show() {}
        hide() {}
        static getInstance() { return { hide() {} }; }
      }
    }
  };
  vm.runInNewContext(source, context, { filename: 'store-admin.js' });
  return { context, elements, calls, toasts };
}

const hidden = el => el.classList.contains('d-none');
const flush = () => new Promise(resolve => setImmediate(resolve));

test('parsePriceCents converte sem float e recusa formatos ambíguos', () => {
  const { context } = loadAdmin();
  const ok = { '69,90': 6990, '69.9': 6990, '69': 6900, '0,01': 1, ' 79,90 ': 7990, '99999999,99': 9999999999 };
  for (const [input, cents] of Object.entries(ok)) {
    assert.equal(context.parsePriceCents(input), cents, input);
  }
  for (const input of ['', '0', '0,00', '-1', '69,999', 'abc', '1e3', '1.000,00', '100000000', null]) {
    assert.equal(context.parsePriceCents(input), null, String(input));
  }
});

test('buildProductPayload: produto normal', () => {
  const { context } = loadAdmin();
  const { payload, error } = context.buildProductPayload({
    name: ' Camiseta de teste ', description: '', salesType: 'standard',
    imageUrl: '', price: '79,90', stock: '2', variants: []
  });
  assert.equal(error, undefined);
  assert.deepEqual(JSON.parse(JSON.stringify(payload)), {
    name: 'Camiseta de teste', description: '', sales_type: 'standard', price: 79.9, stock: 2
  });
});

test('buildProductPayload: pré-venda com tamanhos e imagem', () => {
  const { context } = loadAdmin();
  const { payload, error } = context.buildProductPayload({
    name: 'Camiseta de pré-venda de teste', description: 'x', salesType: 'preorder',
    imageUrl: '/static/imagens/volurya-camiseta-colapsu-prevenda.webp',
    price: '', stock: '',
    variants: [{ label: ' P ', price: '69,90' }, { label: 'GG', price: '79.9' }]
  });
  assert.equal(error, undefined);
  assert.deepEqual(JSON.parse(JSON.stringify(payload)), {
    name: 'Camiseta de pré-venda de teste',
    description: 'x',
    image_url: '/static/imagens/volurya-camiseta-colapsu-prevenda.webp',
    sales_type: 'preorder',
    price: 0,
    stock: 0,
    variants: [
      { label: 'P', price_cents: 6990, display_order: 1 },
      { label: 'GG', price_cents: 7990, display_order: 2 }
    ]
  });
});

test('buildProductPayload recusa o que o backend recusaria', () => {
  const { context } = loadAdmin();
  const base = { name: 'Camiseta', description: '', salesType: 'standard', imageUrl: '', price: '10', stock: '1', variants: [] };
  const pre = { ...base, salesType: 'preorder', price: '', stock: '' };
  const cases = {
    'sem nome': { ...base, name: '  ' },
    'nome com 161 caracteres': { ...base, name: 'x'.repeat(161) },
    'descrição com 1001 caracteres': { ...base, description: 'ç'.repeat(1001) },
    'preço com três casas': { ...base, price: '10,999' },
    'preço zero': { ...base, price: '0' },
    'estoque fracionado': { ...base, stock: '1.5' },
    'estoque negativo': { ...base, stock: '-1' },
    'pré-venda sem tamanhos': pre,
    'tamanhos repetidos': { ...pre, variants: [{ label: 'P', price: '10' }, { label: 'p', price: '12' }] },
    'tamanho sem preço': { ...pre, variants: [{ label: 'P', price: '' }] },
    'tamanho sem nome': { ...pre, variants: [{ label: ' ', price: '10' }] },
    '33 tamanhos': { ...pre, variants: Array.from({ length: 33 }, (_, i) => ({ label: `T${i}`, price: '10' })) },
    'imagem externa': { ...base, imageUrl: 'https://exemplo.invalid/x.png' },
    'imagem protocolo-relativa': { ...base, imageUrl: '//exemplo.invalid/x.png' },
    'imagem com ..': { ...base, imageUrl: '/static/imagens/../x.png' },
    'imagem com barra dupla': { ...base, imageUrl: '/static/imagens//x.png' },
    'imagem gif': { ...base, imageUrl: '/static/imagens/x.gif' },
    'imagem com query': { ...base, imageUrl: '/static/imagens/x.png?v=1' },
    'imagem com TAB': { ...base, imageUrl: '/static/imagens/x\t.png' },
    'imagem com barra invertida': { ...base, imageUrl: '/static/imagens/\\x.png' },
    'só a pasta': { ...base, imageUrl: '/static/imagens/' }
  };
  for (const [name, form] of Object.entries(cases)) {
    const result = context.buildProductPayload(form);
    assert.ok(result.error, `${name}: deveria ser recusado`);
    assert.equal(result.payload, undefined, name);
  }
});

test('modal: escolher pré-venda troca preço/estoque pela lista de tamanhos', () => {
  const { context, elements } = loadAdmin();
  context.resetModal();
  assert.ok(hidden(elements.variantsSection));
  assert.ok(!hidden(elements.priceGroup));

  elements.productSalesType.value = 'preorder';
  elements.productSalesType.dispatch('change');
  assert.ok(!hidden(elements.variantsSection));
  assert.ok(hidden(elements.priceGroup));
  assert.ok(hidden(elements.stockGroup));
  assert.ok(!hidden(elements.imageGroup));
});

test('modal: cadastro de pré-venda envia tamanhos digitados e ignora o removido', async () => {
  const { context, elements, calls, toasts } = loadAdmin();
  context.resetModal();
  elements.productName.value = 'Camiseta de pré-venda de teste';
  elements.productImage.value = '/static/imagens/volurya-camiseta-colapsu-prevenda.webp';
  elements.productSalesType.value = 'preorder';
  elements.productSalesType.dispatch('change');

  for (let i = 0; i < 3; i++) elements.addVariantBtn.click();
  const rows = () => elements.variantsList.children;
  const fill = (row, label, price) => {
    row.children[0].type(label);
    row.children[1].type(price);
  };
  fill(rows()[0], 'Descartar', '1,00');
  fill(rows()[1], 'P', '69,90');
  fill(rows()[2], 'M', '74,90');
  rows()[0].children[2].click(); // remove o primeiro
  assert.equal(rows().length, 2);
  assert.equal(rows()[0].children[0].value, 'P', 'a lista redesenhada mantém o que foi digitado');

  await elements.saveProductBtn.onclick();
  await flush();

  const post = calls.find(c => c.method === 'POST');
  assert.ok(post, 'POST não foi chamado');
  assert.equal(post.url, '/api/products');
  assert.equal(post.body.sales_type, 'preorder');
  assert.deepEqual(post.body.variants, [
    { label: 'P', price_cents: 6990, display_order: 1 },
    { label: 'M', price_cents: 7490, display_order: 2 }
  ]);
  assert.deepEqual(toasts.filter(t => t.type === 'danger'), []);
  assert.equal(calls.filter(c => c.method === 'GET').length, 1, 'lista não foi recarregada');
});

test('modal: erro de validação não chama a API', async () => {
  const { context, elements, calls, toasts } = loadAdmin();
  context.resetModal();
  elements.productName.value = 'Camiseta';
  elements.productPrice.value = '79,999';
  elements.productStock.value = '1';
  await elements.saveProductBtn.onclick();
  assert.equal(calls.length, 0);
  assert.equal(toasts.at(-1).type, 'danger');
});

test('modal: Novo Produto limpa os tamanhos de um cadastro anterior', () => {
  const { context, elements } = loadAdmin();
  context.resetModal();
  elements.productSalesType.value = 'preorder';
  elements.productSalesType.dispatch('change');
  elements.addVariantBtn.click();
  context.resetModal();
  assert.equal(elements.variantsList.children.length, 0);
  assert.equal(elements.productSalesType.value, 'standard');
  assert.ok(hidden(elements.variantsSection));
});

test('editar pré-venda: modal preenchido com os tamanhos e PUT com variantes', async () => {
  const preorder = {
    id_product: 9, name: 'Pré-venda de teste', description: 'desc', price: 69.9, stock: 0,
    sales_type: 'preorder', image_url: '/static/imagens/volurya-camiseta-colapsu-prevenda.webp',
    variants: [{ id: 1, label: 'P', price_cents: 6990 }, { id: 2, label: 'M', price_cents: 7490 }]
  };
  const { context, elements, calls, toasts } = loadAdmin({ products: [preorder] });
  await context.loadProducts();
  const row = elements['products-list'].children[0];
  const [editBtn] = row.children[1].children;
  assert.equal(editBtn.disabled, false);
  assert.match(row.children[0].textContent, /Pré-venda - 2 tamanho\(s\)/);

  editBtn.click();
  assert.equal(elements.productModalLabel.textContent, 'Editar Produto');
  assert.equal(elements.productSalesType.value, 'preorder');
  assert.ok(!hidden(elements.variantsSection));
  assert.ok(hidden(elements.priceGroup));
  const rows = () => elements.variantsList.children;
  assert.deepEqual(rows().map(r => [r.children[0].value, r.children[1].value]), [['P', '69,90'], ['M', '74,90']]);

  rows()[1].children[1].type('79,90');   // muda o preço do M
  elements.addVariantBtn.click();
  rows()[2].children[0].type('GG');
  rows()[2].children[1].type('84,90');
  await elements.saveProductBtn.onclick();
  await flush();

  const put = calls.find(c => c.method === 'PUT');
  assert.ok(put, 'PUT não foi chamado');
  assert.equal(put.url, '/api/products/9');
  assert.equal(put.body.sales_type, 'preorder');
  assert.equal(put.body.image_url, '/static/imagens/volurya-camiseta-colapsu-prevenda.webp');
  assert.deepEqual(put.body.variants.map(v => [v.label, v.price_cents]), [['P', 6990], ['M', 7990], ['GG', 8490]]);
  assert.deepEqual(toasts.filter(t => t.type === 'danger'), []);
});

test('editar produto normal aceita preço com vírgula', async () => {
  const product = { id_product: 5, name: 'Camiseta de teste', price: 79.9, stock: 2, sales_type: 'standard' };
  const { context, elements, calls } = loadAdmin({ products: [product] });
  context.editProduct(product);
  assert.ok(hidden(elements.variantsSection));
  assert.equal(elements.productPrice.value, '79,90');
  assert.equal(elements.productStock.value, '2');
  elements.productPrice.value = '89,90';
  await elements.saveProductBtn.onclick();

  const put = calls.find(c => c.method === 'PUT');
  assert.ok(put, 'PUT não foi chamado');
  assert.equal(put.url, '/api/products/5');
  assert.equal(put.body.price, 89.9);
  assert.equal(put.body.stock, 2);
  assert.equal(put.body.sales_type, 'standard');
});

test('editar mantém a imagem do R2 já gravada, mas recusa trocar por outra externa', async () => {
  const r2 = 'https://imagens.exemplo.invalid/products/123.webp';
  const product = { id_product: 5, name: 'Camiseta de teste', price: 79.9, stock: 2, sales_type: 'standard', image_url: r2 };
  const { context, elements, calls, toasts } = loadAdmin({ products: [product] });

  context.editProduct(product);
  await elements.saveProductBtn.onclick();
  assert.equal(calls.find(c => c.method === 'PUT')?.body.image_url, r2);

  context.editProduct(product);
  elements.productImage.value = 'https://imagens.exemplo.invalid/products/999.webp';
  const before = calls.length;
  await elements.saveProductBtn.onclick();
  assert.equal(calls.length, before, 'não pode enviar imagem externa nova');
  assert.equal(toasts.at(-1).type, 'danger');
});

test('Novo Produto depois de editar volta ao modo criação', async () => {
  const product = { id_product: 5, name: 'Camiseta de teste', price: 79.9, stock: 2, sales_type: 'standard' };
  const { context, elements, calls } = loadAdmin({ products: [product] });
  context.editProduct(product);
  context.resetModal();
  assert.equal(elements.productModalLabel.textContent, 'Novo Produto');
  assert.equal(elements.productName.value, '');
  elements.productName.value = 'Outra camiseta';
  elements.productPrice.value = '50';
  elements.productStock.value = '1';
  await elements.saveProductBtn.onclick();
  assert.equal(calls.find(c => c.method !== 'GET')?.method, 'POST');
});

test('buildProductPayload aceita descrição de 1000 caracteres, inclusive acentuados e emoji', () => {
  const { context } = loadAdmin();
  const base = { name: 'Camiseta', salesType: 'standard', imageUrl: '', price: '10', stock: '1', variants: [] };
  // 1000 emoji = 2000 unidades UTF-16, mas 1000 caracteres para o backend.
  for (const description of ['ç'.repeat(1000), '🤘'.repeat(1000)]) {
    const { error } = context.buildProductPayload({ ...base, description });
    assert.equal(error, undefined);
  }
});
