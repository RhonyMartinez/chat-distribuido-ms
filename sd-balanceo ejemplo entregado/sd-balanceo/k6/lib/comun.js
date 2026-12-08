// Utilidades compartidas por los 8 escenarios de prueba.
import http from 'k6/http';
import { check, fail } from 'k6';
import { Counter } from 'k6/metrics';
import exec from 'k6/execution';
import { textSummary } from 'https://jslib.k6.io/k6-summary/0.0.2/index.js';

export const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';
const RESULTADOS = __ENV.RESULTADOS_DIR || 'resultados';

// IDs de instancia definidos en docker-compose.yml (hostname de cada contenedor).
export const INSTANCIAS = {
  gateway: ['gateway-1', 'gateway-2'],
  cursos: ['cursos-1', 'cursos-2', 'cursos-3'],
  matriculas: ['matriculas-1', 'matriculas-2'],
};

// Contadores de peticiones atendidas por instancia, leídos de las cabeceras.
export const porGateway = new Counter('atendidas_por_gateway');            // X-Gateway
export const porCursos = new Counter('atendidas_por_cursos');              // X-Instance en /api/cursos
export const porMatriculas = new Counter('atendidas_por_matriculas');      // X-Instance en /api/matriculas
export const internas = new Counter('llamadas_matriculas_a_cursos');       // X-Cursos-Instance

// k6 solo muestra en el resumen las sub-métricas que tienen umbral, así que
// se declaran umbrales "siempre verdaderos" (count>=0) por cada instancia.
export function umbralesDistribucion(tagsExtra = {}) {
  const u = {};
  const sufijo = Object.entries(tagsExtra).map(([k, v]) => `,${k}:${v}`).join('');
  const add = (metrica, ids) => ids.forEach((id) => { u[`${metrica}{instancia:${id}${sufijo}}`] = ['count>=0']; });
  add('atendidas_por_gateway', INSTANCIAS.gateway);
  add('atendidas_por_cursos', INSTANCIAS.cursos);
  add('atendidas_por_matriculas', INSTANCIAS.matriculas);
  add('llamadas_matriculas_a_cursos', INSTANCIAS.cursos);
  return u;
}

// Registra qué instancias atendieron una respuesta.
export function registrar(res, tags = {}) {
  const gw = res.headers['X-Gateway'];
  const inst = res.headers['X-Instance'];
  const interna = res.headers['X-Cursos-Instance'];
  if (gw) porGateway.add(1, { instancia: gw, ...tags });
  if (inst && inst.startsWith('cursos')) porCursos.add(1, { instancia: inst, ...tags });
  if (inst && inst.startsWith('matriculas')) porMatriculas.add(1, { instancia: inst, ...tags });
  if (interna) internas.add(1, { instancia: interna, ...tags });
}

// ── Operaciones de negocio ───────────────────────────────────────────────

function pedir(metodo, ruta, nombre, cuerpo, tags, esperados) {
  const params = {
    tags: { name: nombre, ...tags },
    headers: { 'Content-Type': 'application/json' },
    responseCallback: http.expectedStatuses(...esperados),
  };
  const res = metodo === 'GET'
    ? http.get(`${BASE_URL}${ruta}`, params)
    : http.post(`${BASE_URL}${ruta}`, cuerpo ? JSON.stringify(cuerpo) : null, params);
  check(res, { [`${nombre} → ${esperados.join('/')}`]: (r) => esperados.includes(r.status) }, tags);
  registrar(res, tags);
  return res;
}

export const listarCursos = (tags = {}) => pedir('GET', '/api/cursos', 'GET /cursos', null, tags, [200]);
export const obtenerCurso = (id, tags = {}) => pedir('GET', `/api/cursos/${id}`, 'GET /cursos/{id}', null, tags, [200]);
export const reporte = (tags = {}) => pedir('GET', '/api/cursos/reporte', 'GET /cursos/reporte', null, tags, [200]);
export const disponibilidad = (id, tags = {}) =>
  pedir('GET', `/api/matriculas/disponibilidad/${id}`, 'GET /matriculas/disponibilidad/{id}', null, tags, [200]);

// 409 (duplicada o sin cupo) es una respuesta de negocio válida, no un fallo.
export function matricular(cursoId, tags = {}) {
  const codigo = String(1000000000 + Math.floor(Math.random() * 8999999999)).slice(0, 10);
  return pedir('POST', '/api/matriculas', 'POST /matriculas',
    { codigo_estudiante: codigo, curso_id: cursoId, periodo: '2026-2' }, tags, [201, 409]);
}

// ── Datos de prueba ──────────────────────────────────────────────────────

// Se llama en setup(): verifica que el sistema responde y obtiene los IDs.
export function prepararDatos() {
  const res = http.get(`${BASE_URL}/api/cursos`, { tags: { name: 'setup' } });
  if (res.status !== 200) {
    fail(`El sistema no responde en ${BASE_URL} (status ${res.status}). ¿Ejecutaste "docker compose up -d --wait"?`);
  }
  const cursos = res.json();
  const carga = cursos.find((c) => c.codigo === 'SD-LAB-CARGA');
  return {
    ids: cursos.filter((c) => c.codigo !== 'SD-LAB-CARGA').map((c) => c.id),
    cursoCarga: carga ? carga.id : cursos[0].id,
  };
}

const azar = (lista) => lista[Math.floor(Math.random() * lista.length)];

// Tráfico mixto "realista": mayormente lecturas, algo de cálculo pesado y
// algunas escrituras que atraviesan los dos servicios.
export function traficoMixto(datos, tags = {}) {
  const r = Math.random();
  if (r < 0.40) return listarCursos(tags);
  if (r < 0.65) return obtenerCurso(azar(datos.ids), tags);
  if (r < 0.85) return disponibilidad(azar(datos.ids), tags);
  if (r < 0.95) return reporte(tags);
  return matricular(datos.cursoCarga, tags);
}

// Fase según el tiempo transcurrido de la prueba (para escenarios con eventos).
export function fase(limites) {
  const s = exec.instance.currentTestRunDuration / 1000;
  for (const [nombre, hasta] of limites) {
    if (s < hasta) return nombre;
  }
  return limites[limites.length - 1][0];
}

// ── Resumen ──────────────────────────────────────────────────────────────

// Construye handleSummary: resumen estándar + tablas de sub-métricas
// (reparto por instancia, por fase o por nivel) + JSON en resultados/.
export function resumen(nombre) {
  return function handleSummary(data) {
    const grupos = {};
    for (const [clave, m] of Object.entries(data.metrics)) {
      const match = clave.match(/^([\w.]+)\{(.+)\}$/);
      if (!match) continue;
      const [, metrica, tagsTexto] = match;
      (grupos[metrica] = grupos[metrica] || []).push({ tags: tagsTexto, m });
    }

    let extra = '\n══════════ DESGLOSE ══════════\n';
    for (const [metrica, filas] of Object.entries(grupos)) {
      extra += `\n▸ ${metrica}\n`;
      // El porcentaje se calcula dentro de cada grupo con las mismas
      // etiquetas salvo "instancia" (p. ej., por fase).
      const resto = (t) => t.split(',').filter((p) => !p.startsWith('instancia:')).join(',');
      const totales = {};
      for (const f of filas) totales[resto(f.tags)] = (totales[resto(f.tags)] || 0) + (f.m.values.count || 0);
      const orden = (t) => `${resto(t)}|${t}`;
      for (const { tags, m } of filas.sort((a, b) => orden(a.tags).localeCompare(orden(b.tags)))) {
        const v = m.values;
        let texto;
        if (m.type === 'counter') {
          const total = totales[resto(tags)];
          const pct = total ? (100 * v.count) / total : 0;
          texto = `${String(v.count).padStart(7)}  ${pct.toFixed(1).padStart(5)}%  ${'█'.repeat(Math.round(pct / 2.5))}`;
        } else if (m.type === 'rate') {
          texto = `${(100 * v.rate).toFixed(2).padStart(7)}%`;
        } else if (m.type === 'trend') {
          const n = (x) => (x || 0).toFixed(0);
          texto = `p95=${n(v['p(95)'])} ms  prom=${n(v.avg)} ms  máx=${n(v.max)} ms`;
        } else {
          texto = JSON.stringify(v);
        }
        extra += `   ${tags.padEnd(38)} ${texto}\n`;
      }
    }
    extra += '\n(Instancias con 0 no recibieron tráfico: apagadas o no levantadas.)\n';

    const sello = new Date().toISOString().replace(/[:.]/g, '-');
    const etiqueta = __ENV.ETIQUETA ? `-${__ENV.ETIQUETA}` : '';
    return {
      stdout: textSummary(data, { indent: ' ', enableColors: true }) + extra,
      [`${RESULTADOS}/${nombre}${etiqueta}-${sello}.json`]: JSON.stringify(data, null, 2),
    };
  };
}
