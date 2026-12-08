// Escenario 08 · Caída de un API gateway
// Topología completa. scripts/prueba.sh 08 ejecuta esta prueba y:
//   a los CAIDA_EN s   → docker kill gateway-1
//   a los RECUPERA_EN s → docker start gateway-1
// Objetivo: ver cómo HAProxy saca al gateway caído (2 health checks
// fallidos ≈ 4 s), envía todo al otro y lo reincorpora al volver.
// Observar en vivo: http://localhost:8404 (estadísticas de HAProxy).
// Pregunta para discutir: ¿qué pasaría si se cae HAProxy o Consul?
import { sleep } from 'k6';
import { prepararDatos, traficoMixto, fase, umbralesDistribucion, resumen } from './lib/comun.js';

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
    caida_gateway: { executor: 'constant-vus', vus: 30, duration: `${RECUPERA + 40}s` },
  },
  thresholds: umbrales,
};

export const setup = prepararDatos;

export default function (datos) {
  traficoMixto(datos, { fase: fase(FASES) });
  sleep(0.3);
}

export const handleSummary = resumen('08-caida-gateway');
