const search = document.getElementById('search');
const results = document.getElementById('results');
const chips = [...document.querySelectorAll('[data-filter]')];
const cards = document.querySelectorAll('.card');
const sections = document.querySelectorAll('[data-section-block]');
let filter = 'all';

function apply() {
  const words = search.value.toLowerCase().split(/\s+/).filter(Boolean);
  let shown = 0;
  for (const card of cards) {
    const { rtl, section, search: searchableText } = card.dataset;
    const inFilter = filter === 'all' || (filter === 'rtl' ? rtl === 'yes' : section === filter);
    const visible = inFilter && words.every((word) => searchableText.includes(word));
    card.hidden = !visible;
    if (visible) shown += 1;
  }
  for (const section of sections) {
    section.hidden = !section.querySelector('.card:not([hidden])');
  }
  results.textContent = shown + (shown === 1 ? ' template' : ' templates');
}

for (const chip of chips) {
  chip.addEventListener('click', () => {
    filter = chip.dataset.filter;
    for (const other of chips) other.setAttribute('aria-pressed', String(other === chip));
    apply();
  });
}
search.addEventListener('input', apply);
apply();
