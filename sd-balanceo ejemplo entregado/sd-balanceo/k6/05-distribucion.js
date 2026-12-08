// Escenario 05 · Distribución del balanceo
// Topología completa. Objetivo: comprobar que el round robin reparte de
// forma pareja en los tres niveles:
//   HAProxy → gateways        (atendidas_por_gateway)
//   gateway → instancias      (atendidas_por_cursos / atendidas_por_matriculas)
//   ms-matriculas → ms-cursos (llamadas_matriculas_a_cursos)
// Con 2 instancias, cada una debería quedar cerca del 50 %.
import { sleep } from 'k6';
import { prepararDatos, listarCursos, disponibilidad, umbralesDistribucion, resumen } from './lib/comun.js';

export const options = {
  scenarios: {
    distribucion: { executor: 'constant-vus', vus: 30, duration: '1m' },
  },
  thresholds: {
    http_req_failed: ['rate<0.01'],
    ...umbralesDistribucion(),
  },
};

export const setup = prepararDatos;

export default function (datos) {
  listarCursos();                                                   // gateway → ms-cursos
  disponibilidad(datos.ids[Math.floor(Math.random() * datos.ids.length)]); // gateway → ms-matriculas → ms-cursos
  sleep(0.5);
}

export const handleSummary = resumen('05-distribucion');
