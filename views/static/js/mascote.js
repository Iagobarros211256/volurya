// Mascote do site: um clique na personagem troca a fala do balão.
// A primeira fala já vem no HTML; as outras ficam em data-falas (JSON).
(function () {
  function iniciarMascote(raiz) {
    const balao = raiz.querySelector('[data-mascote-balao]');
    const botao = raiz.querySelector('[data-mascote-botao]');
    if (!balao || !botao) return;

    let falas = [];
    try {
      falas = JSON.parse(raiz.dataset.falas || '[]');
    } catch {
      falas = [];
    }
    falas = Array.isArray(falas)
      ? falas.filter(f => typeof f === 'string' && f.trim() !== '')
      : [];
    if (falas.length < 2) return; // só a fala do HTML: nada a trocar

    let atual = Math.max(0, falas.indexOf(balao.textContent.trim()));
    botao.addEventListener('click', () => {
      atual = (atual + 1) % falas.length;
      balao.textContent = falas[atual]; // texto, nunca HTML
      raiz.classList.remove('vol-mascote--reage');
      void raiz.offsetWidth; // reinicia a animação a cada clique
      raiz.classList.add('vol-mascote--reage');
    });
  }

  document.querySelectorAll('[data-mascote]').forEach(iniciarMascote);
})();
