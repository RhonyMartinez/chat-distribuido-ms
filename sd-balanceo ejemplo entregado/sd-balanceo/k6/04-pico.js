// Escenario 04 · Pico (spike)
// Topología completa. Carga tranquila, ráfaga repentina de 150 usuarios y
// regreso a la calma. Objetivo: ver cómo reacciona el sistema a una ráfaga
// y si se recupera (latencia de la fase "recuperacion" ≈ fase "calma").
import { sleep } from 'k6';
import { prepararDatos, traficoMixto, fase, resumen } from './lib/comun.js';

const FASES = [['calma', 30], ['pico', 70], ['recuperacion', 9999]];

const umbrales = {};
for (const [f] of FASES) {
  umbrales[`http_req_duration{fase:${f}}`] = ['p(95)<1000'];
  umbrales[`http_req_failed{fase:${f}}`] = ['rate<0.05'];
}

export const options = {
  scenarios: {
    pico: {
      executor: 'ramping-vus',
      startVUs: 5,
      stages: [
        { duration: '30s', target: 5 },   // calma
        { duration: '10s', target: 150 }, // ráfaga
        { duration: '20s', target: 150 }, // pico sostenido
        { duration: '10s', target: 5 },   // caída de la ráfaga
        { duration: '1m', target: 5 },    // recuperación
      ],
    },
  },
  thresholds: umbrales,
};

export const setup = prepararDatos;

export default function (datos) {
  traficoMixto(datos, { fase: fase(FASES) });
  sleep(0.5);
}

export const handleSummary = resumen('04-pico');
