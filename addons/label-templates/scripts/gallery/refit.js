function scale(node, factor) {
  for (const target of [node, ...node.querySelectorAll('tspan')]) {
    for (const name of ['font-size', 'dy', 'letter-spacing', 'stroke-width']) {
      const value = target.getAttribute(name);
      if (value !== null) target.setAttribute(name, String(Number(value) * factor));
    }
  }
}
function refit() {
  for (const group of document.querySelectorAll('g[data-fit]')) {
    const [width, height, top, lineHeight, ascent, descent, em] = group.dataset.fit.split(' ').map(Number);
    const lines = [...group.querySelectorAll(':scope > text')];
    const longest = Math.max(...lines.map((line) => line.getComputedTextLength()));
    const factor = Math.min(1, width / longest);
    if (!(factor < 0.995)) continue;
    const size = em * factor;
    const box = size * lineHeight;
    const block = box * lines.length;
    const valign = group.dataset.valign;
    const first = valign === 'top' ? top : valign === 'bottom' ? top + height - block : top + (height - block) / 2;
    lines.forEach((line, index) => {
      line.setAttribute('y', String(first + index * box + (size * (lineHeight + ascent - descent)) / 2));
      scale(line, factor);
    });
  }
}
document.fonts.ready.then(refit);
