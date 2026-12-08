// Escenario 03 · Estrés
// Topología completa. Se sube la carga por niveles (50 → 100 → 150 → 200
// usuarios) para encontrar el punto de quiebre: desde qué nivel se dispara
// la latencia p95 o aparecen errores. Los umbrales NO abortan la prueba.
import { sleep } from 'k6';
import exec from 'k6/execution';
import { prepararDatos, traficoMixto, resumen } from './lib/comun.js';

const NIVELES = [50, 100, 150, 200];

// Nivel de carga en el que está la prueba (según usuarios activos).
function nivel() {
  const vus = exec.instance.vusActive;
  return String(NIVELES.find((n) => vus <= n) || NIVELES[NIVELES.length - 1]);
}

const umbralesPorNivel = {};
for (const n of NIVELES) {
  umbralesPorNivel[`http_req_duration{nivel:${n}}`] = ['p(95)<1000'];
  umbralesPorNivel[`http_req_failed{nivel:${n}}`] = ['rate<0.05'];
}

export const options = {
  scenarios: {
    estres: {
      executor: 'ramping-vus',
      startVUs: 0,
      stages: [
        { duration: '1m', target: 50 },
        { duration: '1m', target: 100 },
        { duration: '1m', target: 150 },
        { duration: '1m', target: 200 },
        { duration: '30s', target: 0 },
      ],
      gracefulRampDown: '10s',
    },
  },
  thresholds: umbralesPorNivel, // ver en el desglose en qué nivel se rompen
};

export const setup = prepararDatos;

export default function (datos) {
  traficoMixto(datos, { nivel: nivel() });
  sleep(0.5);
}

export const handleSummary = resumen('03-estres');
