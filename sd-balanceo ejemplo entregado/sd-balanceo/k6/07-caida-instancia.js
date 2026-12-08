// Escenario 07 · Caída de una instancia de microservicio
// Topología completa. scripts/prueba.sh 07 ejecuta esta prueba y:
//   a los CAIDA_EN s   → docker kill cursos-1  (muere sin darse de baja)
//   a los RECUPERA_EN s → docker start cursos-1
// Objetivo: medir la ventana de errores hasta que Consul detecta la caída
// (health check cada 2 s) y verificar que la instancia vuelve a la rotación.
import { sleep } from 'k6';
import { prepararDatos, listarCursos, obtenerCurso, disponibilidad, fase, umbralesDistribucion, resumen } from './lib/comun.js';

const CAIDA = Number(__ENV.CAIDA_EN || 30);
const RECUPERA = Number(__ENV.RECUPERA_EN || 70);
const FASES = [['antes', CAIDA], ['caida', RECUPERA], ['recuperada', 9999]];

const umbrales = {};
for (const [f] of FASES) {
  umbrales[`http_req_failed{fase:${f}}`] = ['rate<0.05'];
  umbrales[`http_req_duration{fase:${f}}`] = ['p(95)<1000'];
  Object.assign(umbrales, umbralesDistribucion({ fase: f }));
}

export const options = {
  scenarios: {
    caida_instancia: { executor: 'constant-vus', vus: 30, duration: `${RECUPERA + 40}s` },
  },
  thresholds: umbrales,
};

export const setup = prepararDatos;

export default function (datos) {
  const tags = { fase: fase(FASES) };
  const id = datos.ids[Math.floor(Math.random() * datos.ids.length)];
  const r = Math.random();
  if (r < 0.4) listarCursos(tags);
  else if (r < 0.7) obtenerCurso(id, tags);
  else disponibilidad(id, tags); // también sufre la caída (llamada interna)
  sleep(0.3);
}

export const handleSummary = resumen('07-caida-instancia');
