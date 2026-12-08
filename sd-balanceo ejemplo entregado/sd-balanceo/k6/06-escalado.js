// Escenario 06 · Escalado horizontal
// Se ejecuta 3 veces con 1, 2 y 3 instancias de ms-cursos
// (scripts/prueba.sh 06 lo hace automáticamente).
// Usa tasa de llegada constante: k6 envía TASA peticiones/s al endpoint
// pesado sin importar cuánto tarde el sistema. Si el sistema no da abasto,
// sube la latencia y aparecen "dropped_iterations".
// Comparar entre corridas: http_reqs/s, p95 y dropped_iterations.
import { prepararDatos, reporte, umbralesDistribucion, resumen } from './lib/comun.js';

const TASA = Number(__ENV.TASA || 20);
const INSTANCIAS = __ENV.INSTANCIAS || '?';

export const options = {
  scenarios: {
    escalado: {
      executor: 'constant-arrival-rate',
      rate: TASA,
      timeUnit: '1s',
      duration: '1m',
      preAllocatedVUs: 50,
      maxVUs: 300,
    },
  },
  thresholds: {
    http_req_failed: ['rate<0.05'],
    http_req_duration: ['p(95)<1000'],
    ...umbralesDistribucion(),
  },
  tags: { instancias_cursos: INSTANCIAS },
};

export const setup = prepararDatos;

export default function () {
  reporte();
}

export const handleSummary = resumen(`06-escalado-${INSTANCIAS}inst`);
