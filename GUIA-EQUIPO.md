# Guía de trabajo en equipo — UniChat

## Estructura acordada

Se adopta el patrón del proyecto de referencia: cada componente Go es una aplicación independiente, con su propio `main.go` y `go.mod`; los servicios que tienen lógica de negocio separan `controllers`, `services`, `repositories`, `entities` y `dto`. El gateway organiza las rutas en `config`, el proxy y sus `controllers`. Redis, RabbitMQ y HAProxy se declaran en el Compose raíz.

Los esqueletos aún no implementan el flujo completo de chat, Pub/Sub, TTL, RabbitMQ, persistencia ni notificaciones. Esta distribución define propiedad de archivos y límites para que cada persona implemente esas piezas sin pisar el trabajo de otra.

## Reparto por carpetas

| Integrante | Carpetas de propiedad exclusiva | Entregables principales |
| --- | --- | --- |
| **Rhony** | `api-gateway/`, `docker/`, `docker-compose.yml`, `go.work`, `README.md`, `.env.example` | Balanceo y rutas del gateway; HAProxy/estadísticas; topología, integración y guía de ejecución. |
| **Jonatan** | `ms-usuarios/`, `ms-salas/` | Registro/consulta con rechazo de duplicados; crear/listar/unirse a salas y preferencia de notificaciones; pruebas de endpoints. |
| **Cristian** | `chat-server/` | WebSocket, Redis Pub/Sub, presencia y escritura con TTL/heartbeat; pruebas de comunicación y reconexión entre instancias. |
| **Sergio** | `ms-historial/`, `worker-notificaciones/`, `sistema-externo/` | RabbitMQ, historial paginado, Telegram y webhook, reintentos/DLQ e idempotencia por `eventId`; pruebas del flujo. |

Cada persona puede organizar internamente su módulo con el patrón `controllers → services → repositories`, y los tipos de red en `dto`. No creen imports de paquetes Go entre servicios: cada módulo se compila y ejecuta por separado.

## Cómo evitar conflictos

- Trabajen únicamente dentro de las carpetas asignadas. Si requieren una variable o cambio de Compose, envíen el nombre, valor por defecto y servicio afectado a Rhony para integrar el cambio.
- Cada servicio tiene su propio `go.mod` y `go.sum`: su responsable gestiona sus dependencias ahí. `go.work` es compartido y lo modifica Rhony solo cuando se agrega o elimina un módulo.
- No cambien los prefijos de ruta acordados: `/api/usuarios`, `/api/salas`, `/api/historial` y `/ws`. Coordinen primero cualquier cambio de contrato JSON.
- El evento común de mensajes debe tener un `eventId` estable, sala, usuario, mensaje y fecha; el mismo identificador se usa en historial y en el sistema externo para deduplicar.
- Cada servicio es dueño de su persistencia. El esqueleto actual usa memoria; los datos se pierden al reiniciar.

## Flujo de trabajo

1. Actualicen la rama principal y creen una rama por tarea, por ejemplo `feat/cristian-redis-presence`.
2. Hagan cambios pequeños dentro de sus carpetas y ejecuten `gofmt` sobre los archivos modificados.
3. Prueben el módulo propio (`go test ./...` desde su carpeta) y abran un PR enfocado con la funcionalidad y evidencia de prueba.
4. Antes de fusionar, una persona distinta revisa contratos, configuración y criterios de aceptación.
5. Después de cada fusión, actualicen su rama con la rama principal antes de continuar. Resuelvan conflictos con el propietario del archivo; nunca descarten un archivo completo para resolverlos.
6. Si trabajan en horarios distintos, dejen un mensaje al cerrar indicando tarea, archivos tocados, estado y bloqueos. Una breve actualización escrita diaria evita cambios de contrato sorpresa.

## Comandos

Desde la raíz, para preparar Compose:

```powershell
docker compose config
docker compose up --build
```

Para trabajar en un módulo directamente:

```powershell
Set-Location .\ms-usuarios
go test ./...
go run .
```

Consultar la raíz de la guía de ejecución y pruebas en [`README.md`](./README.md). No agreguen secretos de Telegram ni `.env` al repositorio.
