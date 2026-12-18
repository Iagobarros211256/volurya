'use strict';

// Cada imagem em views/static/imagens precisa ter o conteúdo que a extensão
// promete: o servidor escolhe o Content-Type pela extensão.

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

const dir = path.join(__dirname, '..', '..', 'views', 'static', 'imagens');

const EXPECTED = { '.jpg': 'jpeg', '.jpeg': 'jpeg', '.png': 'png', '.webp': 'webp', '.gif': 'gif' };

// Exceções conhecidas: nenhuma. Se surgir uma, registre aqui com o motivo.
const KNOWN_EXCEPTIONS = new Map();

function kindOf(bytes) {
  if (bytes[0] === 0xff && bytes[1] === 0xd8 && bytes[2] === 0xff) return 'jpeg';
  if (bytes.subarray(0, 8).equals(Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]))) return 'png';
  if (bytes.toString('latin1', 0, 4) === 'RIFF' && bytes.toString('latin1', 8, 12) === 'WEBP') return 'webp';
  if (bytes.toString('latin1', 0, 4) === 'GIF8') return 'gif';
  return 'desconhecido';
}

function imagesIn(folder) {
  return fs.readdirSync(folder, { withFileTypes: true }).flatMap(entry => {
    const full = path.join(folder, entry.name);
    return entry.isDirectory() ? imagesIn(full) : [full];
  }).filter(file => path.extname(file).toLowerCase() in EXPECTED);
}

test('conteúdo das imagens bate com a extensão', () => {
  const files = imagesIn(dir);
  assert.ok(files.length > 0, 'nenhuma imagem encontrada');
  const wrong = [];
  for (const file of files) {
    const fd = fs.openSync(file, 'r');
    const head = Buffer.alloc(16);
    fs.readSync(fd, head, 0, 16, 0);
    fs.closeSync(fd);
    const kind = kindOf(head);
    const name = path.basename(file);
    const expected = KNOWN_EXCEPTIONS.get(name) ?? EXPECTED[path.extname(file).toLowerCase()];
    if (kind !== expected) wrong.push(`${path.relative(dir, file)}: ${kind}, esperado ${expected}`);
  }
  assert.deepEqual(wrong, []);
});

test('as exceções conhecidas continuam existindo', () => {
  // Se uma for corrigida ou removida, tire-a da lista acima.
  for (const name of KNOWN_EXCEPTIONS.keys()) {
    assert.ok(fs.existsSync(path.join(dir, name)), `${name} não existe mais`);
  }
});

test('toda imagem citada em templates e scripts existe', () => {
  const root = path.join(__dirname, '..', '..');
  const sources = [
    ...fs.readdirSync(path.join(root, 'views', 'templates')).map(f => path.join('views', 'templates', f)),
    ...fs.readdirSync(path.join(root, 'views', 'static', 'js')).map(f => path.join('views', 'static', 'js', f))
  ].filter(f => /\.(html|js)$/.test(f));
  const missing = [];
  for (const rel of sources) {
    // placeholder="..." é só texto de exemplo, como no campo Imagem do painel.
    const text = fs.readFileSync(path.join(root, rel), 'utf8').replace(/placeholder="[^"]*"/g, '');
    // Só referências entre aspas: nomes de arquivo podem ter espaço e parênteses.
    for (const [, ref] of text.matchAll(/["'`](\/static\/imagens\/[^"'`]+)["'`]/g)) {
      if (!fs.existsSync(path.join(root, 'views', ref.replace(/^\//, '')))) missing.push(`${rel}: ${ref}`);
    }
  }
  assert.deepEqual(missing, []);
});
