// Escenario 01 · Línea base
// Topología: 1 gateway, 1 ms-cursos, 1 ms-matriculas (scripts/prueba.sh 01 la prepara).
// Objetivo: medir latencia y throughput de referencia con carga baja,
// para comparar contra los demás escenarios.
import { sleep } from 'k6';
import { prepararDatos, traficoMixto, umbralesDistribucion, resumen } from './lib/comun.js';

export const options = {
  scenarios: {
    linea_base: { executor: 'constant-vus', vus: 10, duration: '1m' },
  },
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(95)<500'],
    ...umbralesDistribucion(),
  },
};

export const setup = prepararDatos;

export default function (datos) {
  traficoMixto(datos);
  sleep(1);
}

export const handleSummary = resumen('01-linea-base');
