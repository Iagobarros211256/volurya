// static/js/store-admin.js

// Declaração explícita das variáveis globais
const loginSection = document.getElementById('login-section') || document.getElementById('loginSection');
const adminSection = document.getElementById('admin-section') || document.getElementById('adminSection');
const productsList = document.getElementById('products-list') || document.getElementById('productsList');

// Verificação de role admin via /api/auth/me
async function isAdmin() {
  try {
    const res = await originalFetch(`${API_BASE}/auth/me`, {
      credentials: 'include'
    });
    if (!res.ok) return false;
    const data = await res.json();
    return data.role === 'admin';
  } catch {
    return false;
  }
}

;(async () => {
  const loggedIn = await isLoggedIn();
  const admin = loggedIn && await isAdmin();
  if (!admin) {
    if (loginSection) { loginSection.classList.remove('d-none'); loginSection.style.display = 'block'; }
    if (adminSection) { adminSection.classList.add('d-none'); adminSection.style.display = 'none'; }
  } else {
    if (loginSection) { loginSection.classList.add('d-none'); loginSection.style.display = 'none'; }
    if (adminSection) { adminSection.classList.remove('d-none'); adminSection.style.display = 'block'; }
    loadProducts();
  }
})();

// Login
document.getElementById('loginForm')?.addEventListener('submit', async (e) => {
  e.preventDefault();
  const email = document.getElementById('email').value.trim();
  const password = document.getElementById('password').value; // sem trim em senha

  try {
    await login(email, password);

    if (!await isAdmin()) {
      showToast('Acesso restrito a administradores', 'danger');
      logout();
      return;
    }

    showToast('Login realizado!', 'success');
    if (loginSection) {
      loginSection.classList.add('d-none');
      loginSection.style.display = 'none';
    }
    if (adminSection) {
      adminSection.classList.remove('d-none');
      adminSection.style.display = 'block';
    }
    loadProducts();
  } catch (err) {
    showToast(err.message || 'Erro ao fazer login', 'danger');
  }
});

// A API devolve o identificador do produto como id_product.
function productIdOf(product) {
  const id = product?.id_product;
  return Number.isInteger(id) && id > 0 ? id : null;
}

// Carrega produtos
async function loadProducts() {
  if (!productsList) return;

  try {
    const res = await fetch(`${API_BASE}/products`);
    if (!res.ok) throw new Error('Erro ao carregar produtos');
    const { data } = await res.json();

    productsList.innerHTML = '';

    if (data.length === 0) {
      const p = document.createElement('p');
      p.textContent = 'Nenhum produto cadastrado.';
      productsList.appendChild(p);
      return;
    }

    data.forEach(p => {
      const div = document.createElement('div');
      div.className = 'd-flex justify-content-between align-items-center mb-2 p-2 bg-secondary rounded';

      // Info do produto — textContent para evitar XSS
      const info = document.createElement('div');
      const price = p.price.toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' });
      const isPreorder = p.sales_type === 'preorder';
      const sizes = Array.isArray(p.variants) ? p.variants.length : 0;
      info.textContent = isPreorder
        ? `${p.name} - Pré-venda - ${sizes} tamanho(s), a partir de ${price}`
        : `${p.name} - ${price} - Estoque: ${p.stock}`;

      // Botões
      const btnGroup = document.createElement('div');

      const editBtn = document.createElement('button');
      editBtn.className = 'btn btn-sm btn-warning me-1';
      editBtn.textContent = 'Editar';
      const productId = productIdOf(p);
      editBtn.dataset.id = productId ?? '';
      editBtn.addEventListener('click', () => editProduct(p));

      const deleteBtn = document.createElement('button');
      deleteBtn.className = 'btn btn-sm btn-danger';
      deleteBtn.textContent = 'Excluir';
      deleteBtn.dataset.id = productId ?? '';
      deleteBtn.addEventListener('click', () => deleteProduct(productId, p.name));

      btnGroup.appendChild(editBtn);
      btnGroup.appendChild(deleteBtn);

      div.appendChild(info);
      div.appendChild(btnGroup);
      productsList.appendChild(div);
    });

  } catch {
    showToast('Erro ao carregar produtos', 'danger');
  }
}

// ---------- Criação de produto (modal) ----------

const MAX_PRICE_CENTS = 9999999999; // NUMERIC(10,2) no banco
const MAX_VARIANTS = 32;
const MAX_DESCRIPTION = 1000; // maxDescriptionRunes no backend

// Converte "69,90" ou "69.90" em centavos sem passar por float.
function parsePriceCents(raw) {
  const text = String(raw ?? '').trim().replace(',', '.');
  if (!/^\d+(\.\d{1,2})?$/.test(text)) return null;
  const [whole, frac = ''] = text.split('.');
  const cents = Number(whole) * 100 + Number(frac.padEnd(2, '0'));
  return Number.isSafeInteger(cents) && cents > 0 && cents <= MAX_PRICE_CENTS ? cents : null;
}

// Mesma regra do backend: caminho estático limpo em /static/imagens/.
function isValidStaticImage(path) {
  if (!path.startsWith('/static/imagens/') || /[?#%\\\u0000-\u001f\u007f]/.test(path)) return false;
  if (!/\.(jpe?g|png|webp)$/i.test(path)) return false;
  const parts = path.split('/').slice(1);
  return parts.every(part => part !== '' && part !== '.' && part !== '..');
}

// Converte centavos em "69,90" para preencher o modal.
function formatCents(cents) {
  return `${Math.floor(cents / 100)},${String(cents % 100).padStart(2, '0')}`;
}

// Monta o corpo do POST/PUT /products ou devolve { error } com a mensagem para o admin.
// Na edição, a imagem já gravada (por exemplo, uma URL do R2) é aceita como está.
function buildProductPayload(form, { currentImage = '' } = {}) {
  const name = String(form.name ?? '').trim();
  if (!name || name.length > 160) return { error: 'Informe um nome de até 160 caracteres.' };

  const description = String(form.description ?? '').trim();
  // Conta caracteres como o backend (utf8.RuneCountInString), não unidades UTF-16.
  if ([...description].length > MAX_DESCRIPTION) {
    return { error: `Descrição deve ter no máximo ${MAX_DESCRIPTION} caracteres.` };
  }
  const payload = { name, description };

  const imageUrl = String(form.imageUrl ?? '').trim();
  if (imageUrl) {
    if (!isValidStaticImage(imageUrl) && !(currentImage && imageUrl === currentImage)) {
      return { error: 'Imagem deve ser um caminho como /static/imagens/arquivo.webp (jpg, png ou webp).' };
    }
    payload.image_url = imageUrl;
  }

  if (form.salesType === 'preorder') {
    const variants = form.variants ?? [];
    if (variants.length === 0) return { error: 'Pré-venda precisa de ao menos um tamanho com preço.' };
    if (variants.length > MAX_VARIANTS) return { error: `Máximo de ${MAX_VARIANTS} tamanhos.` };
    const seen = new Set();
    const out = [];
    for (const [i, v] of variants.entries()) {
      const label = String(v.label ?? '').trim();
      if (!label || label.length > 64) return { error: `Tamanho ${i + 1}: informe o nome do tamanho.` };
      if (seen.has(label.toLowerCase())) return { error: `Tamanho "${label}" repetido.` };
      seen.add(label.toLowerCase());
      const cents = parsePriceCents(v.price);
      if (cents === null) return { error: `Tamanho "${label}": preço inválido (use 69,90).` };
      out.push({ label, price_cents: cents, display_order: i + 1 });
    }
    // O backend define o preço-base pela menor variante.
    return { payload: { ...payload, sales_type: 'preorder', price: 0, stock: 0, variants: out } };
  }

  const cents = parsePriceCents(form.price);
  if (cents === null) return { error: 'Informe um preço positivo com até duas casas (ex.: 79,90).' };
  const stockText = String(form.stock ?? '').trim();
  if (!/^\d+$/.test(stockText)) return { error: 'Estoque deve ser um número inteiro (0 ou mais).' };
  return { payload: { ...payload, sales_type: 'standard', price: cents / 100, stock: Number(stockText) } };
}

// Tamanhos da pré-venda em edição no modal.
const variantRows = [];

function renderVariants() {
  const list = document.getElementById('variantsList');
  if (!list) return;
  list.innerHTML = '';
  variantRows.forEach((row, i) => {
    const line = document.createElement('div');
    line.className = 'input-group mb-2';

    const label = document.createElement('input');
    label.className = 'form-control bg-dark text-white border-secondary';
    label.placeholder = 'Tamanho (ex.: P)';
    label.maxLength = 64;
    label.value = row.label;
    label.setAttribute('aria-label', `Tamanho ${i + 1}`);
    label.addEventListener('input', () => { row.label = label.value; });

    const price = document.createElement('input');
    price.className = 'form-control bg-dark text-white border-secondary';
    price.placeholder = 'Preço (ex.: 69,90)';
    price.inputMode = 'decimal';
    price.value = row.price;
    price.setAttribute('aria-label', `Preço do tamanho ${i + 1}`);
    price.addEventListener('input', () => { row.price = price.value; });

    const remove = document.createElement('button');
    remove.type = 'button';
    remove.className = 'btn btn-outline-danger';
    remove.textContent = 'Remover';
    remove.addEventListener('click', () => {
      variantRows.splice(i, 1);
      renderVariants();
    });

    line.appendChild(label);
    line.appendChild(price);
    line.appendChild(remove);
    list.appendChild(line);
  });
}

function addVariantRow() {
  if (variantRows.length >= MAX_VARIANTS) {
    showToast(`Máximo de ${MAX_VARIANTS} tamanhos.`, 'danger');
    return;
  }
  variantRows.push({ label: '', price: '' });
  renderVariants();
}

function toggle(id, visible) {
  document.getElementById(id)?.classList[visible ? 'remove' : 'add']('d-none');
}

// Pré-venda troca preço e estoque pela lista de tamanhos.
function updateModalFields() {
  const preorder = document.getElementById('productSalesType')?.value === 'preorder';
  toggle('variantsSection', preorder);
  toggle('priceGroup', !preorder);
  toggle('stockGroup', !preorder);
}

document.getElementById('productSalesType')?.addEventListener('change', updateModalFields);
document.getElementById('addVariantBtn')?.addEventListener('click', addVariantRow);

// Reseta o modal para criação (chamado pelo botão "Novo Produto").
function resetModal() {
  for (const id of ['productName', 'productDesc', 'productPrice', 'productStock', 'productImage']) {
    const el = document.getElementById(id);
    if (el) el.value = '';
  }
  const salesType = document.getElementById('productSalesType');
  if (salesType) salesType.value = 'standard';
  variantRows.length = 0;
  renderVariants();
  updateModalFields();

  const title = document.getElementById('productModalLabel');
  if (title) title.textContent = 'Novo Produto';
  const saveBtn = document.getElementById('saveProductBtn');
  if (saveBtn) {
    saveBtn.textContent = 'Salvar';
    saveBtn.onclick = saveProduct;
  }
}

// Criação (POST) e edição (PUT) usam o mesmo formulário e as mesmas regras.
async function submitProduct({ productId = null, currentImage = '' } = {}) {
  const value = id => document.getElementById(id)?.value ?? '';
  const { payload, error } = buildProductPayload({
    name: value('productName'),
    description: value('productDesc'),
    salesType: value('productSalesType') || 'standard',
    imageUrl: value('productImage'),
    price: value('productPrice'),
    stock: value('productStock'),
    variants: variantRows
  }, { currentImage });
  if (error) {
    showToast(error, 'danger');
    return;
  }

  const editing = productId !== null;
  try {
    const res = await fetch(editing ? `${API_BASE}/products/${productId}` : `${API_BASE}/products`, {
      method: editing ? 'PUT' : 'POST',
      body: JSON.stringify(payload)
    });

    if (!res.ok) {
      const data = await res.json().catch(() => ({}));
      showToast(data.error || (editing ? 'Erro ao atualizar' : 'Erro ao criar produto'), 'danger');
      return;
    }

    showToast(editing ? 'Produto atualizado!' : 'Produto criado!', 'success');
    bootstrap.Modal.getInstance(document.getElementById('productModal'))?.hide();
    loadProducts();
  } catch {
    showToast('Erro de conexão', 'danger');
  }
}

function saveProduct() {
  return submitProduct();
}

// Editar produto: abre o mesmo modal da criação, já preenchido.
function editProduct(product) {
  const productId = productIdOf(product);
  if (!productId) {
    showToast('Produto sem identificador. Recarregue a página.', 'danger');
    return;
  }

  const set = (id, v) => {
    const el = document.getElementById(id);
    if (el) el.value = v;
  };
  const preorder = product.sales_type === 'preorder';
  set('productName', product.name ?? '');
  set('productDesc', product.description ?? '');
  set('productSalesType', preorder ? 'preorder' : 'standard');
  set('productImage', product.image_url ?? '');
  set('productPrice', preorder ? '' : formatCents(Math.round(product.price * 100)));
  set('productStock', preorder ? '' : String(product.stock ?? 0));

  variantRows.length = 0;
  for (const v of (preorder && Array.isArray(product.variants) ? product.variants : [])) {
    variantRows.push({ label: v.label, price: formatCents(v.price_cents) });
  }
  renderVariants();
  updateModalFields();

  const title = document.getElementById('productModalLabel');
  if (title) title.textContent = 'Editar Produto';
  const saveBtn = document.getElementById('saveProductBtn');
  if (saveBtn) {
    saveBtn.textContent = 'Atualizar';
    saveBtn.onclick = () => submitProduct({ productId, currentImage: product.image_url ?? '' });
  }

  const modal = new bootstrap.Modal(document.getElementById('productModal'));
  modal.show();
}

// Deletar produto com confirmação
async function deleteProduct(id, name) {
  if (!Number.isInteger(id) || id <= 0) {
    showToast('Produto sem identificador. Recarregue a página.', 'danger');
    return;
  }
  if (!confirm(`Deletar "${name}"? Esta ação não pode ser desfeita.`)) return;

  try {
    const res = await fetch(`${API_BASE}/products/${id}`, {
      method: 'DELETE'
    });

    if (!res.ok) {
      const data = await res.json();
      showToast(data.error || 'Erro ao deletar', 'danger');
      return;
    }

    showToast('Produto deletado!', 'success');
    loadProducts();
  } catch {
    showToast('Erro de conexão', 'danger');
  }
}