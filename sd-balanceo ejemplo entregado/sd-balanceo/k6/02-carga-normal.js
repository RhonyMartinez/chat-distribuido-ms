// Escenario 02 · Carga normal
// Topología completa: 2 gateways, 2 ms-cursos, 2 ms-matriculas.
// Objetivo: verificar que el sistema cumple los objetivos de servicio con
// la carga esperada (50 usuarios concurrentes).
import { sleep } from 'k6';
import { prepararDatos, traficoMixto, umbralesDistribucion, resumen } from './lib/comun.js';

export const options = {
  scenarios: {
    carga_normal: {
      executor: 'ramping-vus',
      startVUs: 0,
      stages: [
        { duration: '30s', target: 50 }, // subida
        { duration: '2m', target: 50 },  // carga sostenida
        { duration: '20s', target: 0 },  // bajada
      ],
    },
  },
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(95)<500'],
    'http_req_duration{name:GET /cursos}': ['p(95)<200'],
    'http_req_duration{name:GET /cursos/reporte}': ['p(95)<1500'],
    ...umbralesDistribucion(),
  },
};

export const setup = prepararDatos;

export default function (datos) {
  traficoMixto(datos);
  sleep(Math.random() * 1 + 0.5); // tiempo de "pensar" del usuario: 0,5–1,5 s
}

export const handleSummary = resumen('02-carga-normal');
