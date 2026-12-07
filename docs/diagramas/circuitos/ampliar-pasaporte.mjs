// Homogeneiza el ancho del contenedor del diagrama y agranda el panel "Pasaporte semántico" (.focus-chip)
// de los circuitos HTML.
//
// Contenedor: Archify dimensionaba cada circuito con un ancho distinto (1291 a 1503 px). Aquí todos usan
// el mismo ancho (ANCHO_LIENZO) y el dibujo lo ocupa completo; el alto sigue la proporción de cada
// diagrama, así que no quedan franjas vacías y el texto es lo más grande posible. Los circuitos altos
// (c4, bpmn, subprocesos) hacen scroll de la página, no interno.
//
// Panel: Archify lo fija en 22 rem con texto de 11 px y no ofrece un ajuste. El bloque insertado antes de
// </body>, marcado con <!--policy-sale-pasaporte-->:
//   1. escala el panel (ESCALA) y limita su altura al área del diagrama, con desplazamiento interno;
//   2. lo mantiene dentro del área visible: el visor lo coloca según su tamaño sin escalar, así que un
//      panel alto (varias referencias de código) podía salirse por arriba o por abajo.
// Es idempotente: si el bloque ya existe, lo reemplaza. Hay que volver a correrlo después de regenerar
// un circuito con Archify, porque la regeneración reescribe el HTML completo.
//
// Uso (desde esta carpeta): node ampliar-pasaporte.mjs
import { readFileSync, readdirSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const ESCALA = 1.4;
const ANCHO_LIENZO = "min(1500px, calc(100vw - 2rem))";

const BLOQUE = `<!--policy-sale-pasaporte-->
<style>
.container{max-width:${ANCHO_LIENZO}!important}
.diagram-container{height:auto!important;min-height:0!important;display:block!important;overflow:visible}
.diagram-container>svg{width:100%!important;height:auto!important;max-width:100%!important;display:block}
.focus-chip{transform:scale(${ESCALA});transform-origin:left center;max-height:calc((100% - 2rem) / ${ESCALA});overflow-x:hidden;overflow-y:auto}
/* Más ancho (no más alto): las rutas de la fuente verificada caben en una línea sin recortes. */
.focus-chip{width:min(32rem,calc((100% - 3rem) / ${ESCALA}))}
@media (max-width:720px){.focus-chip{transform:none;max-height:none}}
</style>
<script>
(function () {
  var chip = document.getElementById('focus-chip');
  if (!chip) return;
  var dy = 0;
  function fit() {
    if (chip.hidden || !chip.offsetParent) return;
    var c = chip.offsetParent.getBoundingClientRect();
    var r = chip.getBoundingClientRect();
    var top = r.top - dy, bottom = r.bottom - dy, n = 0, m = 8;
    if (top < c.top + m) n = c.top + m - top;
    else if (bottom > c.bottom - m) n = c.bottom - m - bottom;
    n = Math.round(n);
    if (n !== dy) { dy = n; chip.style.translate = '0 ' + n + 'px'; }
  }
  new MutationObserver(fit).observe(chip, { attributes: true, childList: true, subtree: true });
  window.addEventListener('resize', fit);
  fit();
})();
</script>
<!--/policy-sale-pasaporte-->`;
// También reconoce el formato anterior (solo un <style id="policy-sale-pasaporte">).
const PATRON = /<!--policy-sale-pasaporte-->[\s\S]*?<!--\/policy-sale-pasaporte-->|<style id="policy-sale-pasaporte">[\s\S]*?<\/style>/;

const dir = dirname(fileURLToPath(import.meta.url));
for (const nombre of readdirSync(dir).filter((f) => f.endsWith(".html"))) {
  const ruta = join(dir, nombre);
  const html = readFileSync(ruta, "utf8");
  if (!html.includes(".focus-chip {")) {
    console.log(`omitido  ${nombre} (no tiene pasaporte)`);
    continue;
  }
  // Se quita el bloque anterior (si lo hay) y se inserta de nuevo al final del <body>.
  // Se usan funciones de reemplazo para que "$" del bloque no se interprete como patrón.
  const limpio = html.replace(new RegExp(PATRON.source, "g"), () => "");
  const nuevo = limpio.replace(/<\/body>(?![\s\S]*<\/body>)/, () => `${BLOQUE}\n</body>`);
  if (nuevo !== html) writeFileSync(ruta, nuevo);
  console.log(`ajustado ${nombre}`);
}
