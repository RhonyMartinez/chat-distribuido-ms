# CLAUDE.md — sd-balanceo

Proyecto didáctico del curso **Sistemas Distribuidos** (Ingeniería de Sistemas, FIET, Unicauca).
Sirve para demostrar **balanceo de carga, descubrimiento de servicios, tolerancia a fallos y escalado horizontal**
con microservicios en Go, Consul, un API Gateway propio y HAProxy, medidos con k6.

Este archivo describe la arquitectura y las reglas del proyecto. Léelo antes de modificar código.

---

## 1. Visión general

```
                 ┌──────────────┐
  k6 (cliente) ─▶│   HAProxy    │  :8080 entrada · :8404 estadísticas
                 └──────┬───────┘
              round robin + health check /health
                ┌───────┴────────┐
          ┌─────▼─────┐    ┌─────▼─────┐
          │ gateway-1 │    │ gateway-2 │   API Gateway (Go)
          └─────┬─────┘    └─────┬─────┘
                │  consulta instancias sanas (blocking queries)
                │◀──────────▶ ┌────────┐
                │             │ Consul │  :8500 UI
                │             └────────┘
       ┌────────┴──────────────┐   ▲ registro + health check c/2 s
 ┌─────▼──────┐        ┌───────▼───┴──┐
 │ ms-cursos  │◀───────│ ms-matriculas│   matrículas → cursos también
 │ cursos-1,2 │  vía   │ matriculas-1,2│  se balancea vía Consul
 └─────┬──────┘ Consul └──────┬───────┘
       └──────────┬───────────┘
            ┌─────▼─────┐
            │ PostgreSQL│  bases lógicas: cursos, matriculas
            └───────────┘
```

Hay **dos niveles de balanceo**:

1. **Del lado del servidor (HAProxy → gateways):** da alta disponibilidad al punto de entrada.
2. **Del lado del cliente (gateway → microservicios y ms-matriculas → ms-cursos):** quien llama
   pregunta a Consul qué instancias están sanas y elige con round robin. No hay un balanceador
   intermedio después del gateway.

## 2. Vista de desarrollo (componentes)

| Componente | Tipo | Ubicación |
|---|---|---|
| Cliente de carga | Scripts k6 | `k6/` |
| Balanceador | Configuración HAProxy | `haproxy/haproxy.cfg` |
| API Gateway | Código Go | `gateway/` |
| Registro/descubrimiento | Consul (solo configuración) | `docker-compose.yml` |
| ms-cursos | Código Go | `ms-cursos/` |
| ms-matriculas | Código Go | `ms-matriculas/` |
| Persistencia | PostgreSQL | `db/init.sql` |

## 3. Vista de ejecución (instancias)

| Contenedor | Servicio en Consul | Instancias | Puerto host |
|---|---|---|---|
| `haproxy` | — | 1 | 8080, 8404 |
| `gateway-1`, `gateway-2` | `api-gateway` | 2 | — |
| `consul` | — | 1 (modo dev) | 8500 |
| `cursos-1`, `cursos-2` (+ `cursos-3` con perfil `escalado`) | `ms-cursos` | 2 (3) | — |
| `matriculas-1`, `matriculas-2` | `ms-matriculas` | 2 | — |
| `postgres` | — | 1 | — |

- El **hostname del contenedor es el ID de la instancia** en Consul y en la cabecera `X-Instance`.
- Cada contenedor Go tiene límite de **0,5 CPU y 64 MB** para que el escalado sea visible en un portátil.
- Puntos únicos de falla conscientes (para discutir en clase): HAProxy, Consul y PostgreSQL.
  En producción: HAProxy en pareja con keepalived/VRRP, Consul en clúster de 3–5 servidores (Raft),
  y PostgreSQL con réplicas.

## 4. Estructura de carpetas y capas

Cada microservicio es una carpeta **autocontenida**: no comparte código con los demás.
Cada capa es una subcarpeta (un paquete de Go), igual que los paquetes
`controller/service/repository` de Spring Boot:

```
ms-cursos/
├── main.go          arma las capas y arranca el servidor (equivale a @SpringBootApplication)
├── controlador/     presentación: rutas HTTP, leer JSON, traducir errores a códigos
├── fachada/         negocio: validaciones, reglas, conversión modelo ⇄ dto (+ pruebas)
├── repositorio/     acceso a datos: SQL con PostgreSQL
├── modelo/          entidad Curso y errores de dominio
├── dto/             objetos de entrada y salida de la API
├── consul/          registro y baja de esta instancia en Consul
├── web/             respuestas JSON, servidor, variables de entorno, /health, /info, X-Instance
└── basedatos/       conexión a PostgreSQL con reintentos

ms-matriculas/       igual que ms-cursos, más:
├── cliente/         acceso a datos REMOTOS: llama a ms-cursos vía Consul
└── consul/          además del registro, el Balanceador round robin (blocking queries)

gateway/
├── main.go          rutas /api/cursos y /api/matriculas, registro en Consul
├── proxy.go         proxy inverso con balanceo round robin
├── consul/          registro + Balanceador
└── web/
```

**Sin código compartido a propósito.** `consul/`, `web/` y `basedatos/` se repiten en cada
servicio (ms-cursos solo tiene la parte de registro de Consul, porque no llama a nadie).
Así cada microservicio se puede leer, modificar y desplegar sin tocar los otros, que es la
idea de los microservicios. El costo es la duplicación: un arreglo en `consul/` hay que
aplicarlo en cada servicio que lo tenga. Buen punto para discutir en clase (¿librería
compartida o duplicación?).

Dependencias (siempre en un solo sentido):

```
main → controlador → fachada → repositorio ─┐
                         └───→ cliente ─────┤→ modelo
                     dto ◀── controlador, fachada
```

Reglas:

- **controlador:** solo HTTP. Sin reglas de negocio. Nunca llama al repositorio.
- **fachada:** validaciones, reglas y orquestación. Depende de **interfaces**
  (`repositorio.Repositorio`, `cliente.Cursos`), nunca de PostgreSQL ni de HTTP. Convierte
  `modelo` en `dto`.
- **repositorio:** la única capa que conoce SQL.
- **cliente** (ms-matriculas): usa `consul.Balanceador` para elegir la instancia de ms-cursos.
- **modelo:** entidades, errores de dominio (`ErrNoEncontrado`, `ErrSinCupo`, …) y
  `ErrValidacion` (→ HTTP 400).
- **dto:** solo structs con etiquetas JSON, sin lógica.
- Las fachadas tienen pruebas unitarias con repositorios y clientes falsos (`fachada_test.go`).

## 5. API

Todo se consume a través de HAProxy: `http://localhost:8080`. El gateway enruta por prefijo y quita `/api`.

| Método y ruta pública | Servicio | Descripción |
|---|---|---|
| `GET /api/cursos` | ms-cursos | Lista cursos |
| `GET /api/cursos/{id}` | ms-cursos | Detalle |
| `POST /api/cursos` | ms-cursos | Crea `{codigo, nombre, creditos, cupo}` |
| `GET /api/cursos/reporte` | ms-cursos | **Endpoint pesado** (CPU, configurable con `REPORTE_COSTO`) |
| `POST /api/cursos/{id}/reservas` | ms-cursos | Reserva un cupo (atómico en SQL) |
| `DELETE /api/cursos/{id}/reservas` | ms-cursos | Libera un cupo (compensación) |
| `POST /api/matriculas` | ms-matriculas → ms-cursos | Matricula `{codigo_estudiante, curso_id, periodo}` |
| `GET /api/matriculas/estudiante/{codigo}` | ms-matriculas | Matrículas de un estudiante |
| `GET /api/matriculas/disponibilidad/{cursoId}` | ms-matriculas → ms-cursos | Cupos de un curso (lectura entre servicios) |

Cada instancia expone además `GET /health` (lo usan Consul, HAProxy y Docker) y `GET /info`
(ID, IP, peticiones atendidas). Cada gateway expone `GET /gateway/instancias` con las
instancias sanas que ve en ese momento.

**Cabeceras de observabilidad** (las usa k6 para medir el reparto):

| Cabecera | La pone | Significado |
|---|---|---|
| `X-Gateway` | gateway | Qué gateway enrutó |
| `X-Instance` | microservicio | Qué instancia respondió |
| `X-Cursos-Instance` | ms-matriculas | Qué instancia de ms-cursos llamó internamente |

Datos semilla: 10 cursos del programa + `SD-LAB-CARGA` (cupo 1 000 000), que k6 usa para las
matrículas sin agotar cupos.

## 6. Flujo de una matrícula

1. k6 → HAProxy → gateway-N (round robin).
2. El gateway pide a su `Balanceador` de `ms-matriculas` la siguiente instancia sana y reenvía.
3. La fachada de ms-matriculas valida, verifica duplicados y **reserva cupo** en ms-cursos,
   eligiendo instancia con su propio `Balanceador` de `ms-cursos`.
4. Guarda la matrícula. Si el guardado falla, **compensa** liberando el cupo (mini-Saga).
   Si la compensación falla, solo se registra en el log; es un punto de discusión.
5. La respuesta lleva `X-Gateway`, `X-Instance` y `X-Cursos-Instance`.

## 7. Detección de fallos y tiempos

| Mecanismo | Parámetros | Tiempo aproximado de detección |
|---|---|---|
| Health check de Consul | HTTP `/health` cada 2 s, timeout 1 s | 2–4 s |
| Blocking query en el balanceador | `wait=30s`, responde apenas cambia la lista | inmediato tras Consul |
| HAProxy | `inter 2s fall 2 rise 2` | ≈ 4 s para sacar, ≈ 4 s para reincorporar |
| Baja automática en Consul | `DeregisterCriticalServiceAfter 1m` | 1 min en estado crítico |

Ni el gateway, ni ms-matriculas, ni HAProxy **reintentan** a propósito: así se ve la ventana de
errores en los escenarios 07 y 08. En `haproxy.cfg` hay `retries`/`redispatch` comentados para
comparar.

## 8. Cómo ejecutar

Requisitos: Docker con Compose v2 e internet la primera vez (imágenes y el módulo pgx).

```bash
docker compose up -d --build --wait      # levanta la topología
curl -i localhost:8080/api/cursos         # ver X-Gateway y X-Instance
open http://localhost:8500                # UI de Consul
open http://localhost:8404                # estadísticas de HAProxy
./scripts/prueba.sh 05                    # ejecuta un escenario
docker compose down -v                    # apaga todo
```

Pruebas unitarias: `go test ./...` (la primera vez, `go mod tidy` para descargar pgx y generar `go.sum`).

### Visual Studio Code

`.vscode/` trae tareas (*Terminal → Run Task*), configuraciones de depuración (F5) y extensiones recomendadas.

- **Tareas:** levantar o apagar la topología, agregar `cursos-3`, ver estado y logs, matar o arrancar
  un contenedor, correr las pruebas unitarias, ejecutar cualquier escenario de k6 y lanzar
  peticiones de muestra que muestran `X-Gateway` y `X-Instance`.
- **Depurar ms-cursos:** con la topología arriba, F5 en "Depurar ms-cursos". La instancia
  `cursos-debug` corre en el host (puerto 8090), se registra en Consul como
  `host.docker.internal` y **entra a la rotación**: con un breakpoint en la fachada, una de cada
  tres peticiones a `/api/cursos` se detiene ahí. Mientras está pausada, Consul la ve como
  caída (no responde a `/health`), lo que también sirve para mostrar la detección de fallos.
- **ms-matriculas y gateway en depuración** necesitan llegar desde el host a las IP internas de
  los contenedores. Eso funciona en **Linux**. En Docker Desktop (Windows o macOS) esas IP no son
  alcanzables desde el host: depura `ms-cursos` o usa las pruebas unitarias ("Depurar prueba del
  paquete actual").
- PostgreSQL se publica en `localhost:55432` solo para la depuración.

## 9. Escenarios de prueba (k6)

`./scripts/prueba.sh <NN>` prepara la topología, ejecuta k6 en Docker dentro de la red `sd-red`
y guarda el resumen JSON en `resultados/`. El resumen en consola incluye un **desglose** por
instancia, por fase o por nivel.

| # | Script | Topología | Qué demuestra |
|---|---|---|---|
| 01 | `01-linea-base.js` | 1 gateway, 1 de cada servicio | Latencia y throughput de referencia |
| 02 | `02-carga-normal.js` | Completa | Cumplimiento de objetivos con 50 usuarios |
| 03 | `03-estres.js` | Completa | Punto de quiebre (50→200 usuarios, desglose por nivel) |
| 04 | `04-pico.js` | Completa | Reacción a una ráfaga y recuperación |
| 05 | `05-distribucion.js` | Completa | Reparto parejo en los tres niveles de balanceo |
| 06 | `06-escalado.js` | ms-cursos con 1, 2 y 3 instancias | Escalado horizontal con tasa constante (`TASA`, por defecto 20/s) |
| 07 | `07-caida-instancia.js` | Completa + `docker kill cursos-1` | Ventana de errores y reincorporación |
| 08 | `08-caida-gateway.js` | Completa + `docker kill gateway-1` | Alta disponibilidad del punto de entrada |

Variables útiles: `TASA`, `CAIDA_EN` (30 s), `RECUPERA_EN` (70 s), `K6_IMAGE`.
Si el escalado no se nota en un equipo potente, sube `REPORTE_COSTO` en `docker-compose.yml`
o `TASA`. Si se satura todo desde 1 instancia, bájalos.

## 10. Convenciones para modificar el proyecto

- Go 1.23, un solo módulo (`go.mod` en la raíz), **solo biblioteca estándar** más `github.com/jackc/pgx/v5`. Consul se usa por su API
  HTTP, sin el SDK oficial, para que se vea qué ocurre por debajo.
- Nombres de dominio, comentarios y mensajes en **español**. Identificadores en español
  (`Fachada`, `Repositorio`, `Listar`), salvo los términos técnicos habituales.
- Respetar las capas: un handler nunca llama al repositorio y una fachada nunca escribe HTTP.
- No crear carpetas de código compartido entre servicios. Un microservicio nuevo es una carpeta `ms-<nombre>/` autocontenida, con las mismas subcarpetas (copia `consul/`, `web/` y `basedatos/` si los necesita), y debe: registrarse en Consul con su hostname como ID, exponer `/health`
  e `/info`, usar `web.Instancia.Middleware` (pone `X-Instance`), tener su propia base lógica
  en `db/init.sql`, una ruta en `gateway/main.go` y sus IDs en `k6/lib/comun.js` (`INSTANCIAS`).
- Una instancia nueva de un servicio existente se agrega en `docker-compose.yml` con
  `container_name` y `hostname` iguales; si es un gateway, también en `haproxy.cfg`.
- Mantener las cabeceras `X-Gateway`, `X-Instance` y `X-Cursos-Instance`: los scripts de k6 dependen de ellas.
- Cada cambio en una fachada debe venir con su prueba unitaria. Correr `gofmt` y `go vet ./...`.