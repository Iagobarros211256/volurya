// Endereços de imagem aceitos pela vitrine e pelo carrinho.
// Aceita caminhos do próprio site ("/static/...") e URLs https absolutas
// (imagens do R2). Recusa o que o navegador levaria para outro domínio
// sem parecer: "//host/x.png", "/\host/x.png" (a barra invertida vira
// barra) e caracteres de controle como TAB e quebra de linha, que o
// navegador remove antes de interpretar ("/\t/host" vira "//host").
function isValidImageUrl(url) {
  if (typeof url !== 'string' || url === '') return false;
  if (/[\\\u0000-\u001f\u007f]/.test(url)) return false;
  if (url.startsWith('https://')) return url.length > 'https://'.length;
  return url.startsWith('/') && !url.startsWith('//');
}
