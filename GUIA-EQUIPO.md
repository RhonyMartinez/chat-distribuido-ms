# Guía de trabajo en equipo — UniChat

## Estructura acordada

Se adopta el patrón del proyecto de referencia: cada componente Go es una aplicación independiente, con su propio `main.go` y `go.mod`; los servicios de negocio separan `controllers`, `services`, `repositories`, `entities` y `dto`. El gateway organiza rutas, discovery y proxy. HAProxy balancea entre dos gateways; Consul permite que estos descubran y balanceen instancias saludables. Redis, RabbitMQ y el cliente web se declaran en el Compose raíz.

El flujo base está integrado: la web usa HTTP y WebSocket; `chat-server` distribuye en vivo por Redis Pub/Sub y publica eventos persistentes en RabbitMQ; historial y worker consumen el mismo contrato. El historial incluye mensajes y eventos de conexión/desconexión WebSocket por sala. Estos eventos no representan cambios de membresía permanente; el worker los confirma sin enviarlos a Discord ni Telegram. La propiedad por carpetas sigue siendo útil para revisar y evolucionar el código, pero los cambios de integración se coordinan entre propietarios.

## Reparto por carpetas

| Integrante | Carpetas de propiedad exclusiva | Entregables principales |
| --- | --- | --- |
| **Rhony** | `api-gateway/`, `docker/`, `docker-compose.yml`, `go.work`, `README.md`, `.env.example` | HAProxy, dos gateways, discovery/balanceo Consul, Compose y pruebas de integración. Coordina cambios transversales. |
| **Jonatan** | `ms-usuarios/`, `ms-salas/` | Registro/consulta de usuarios en PostgreSQL; salas, miembros y preferencia `notificationsActive` persistidos en sus bases lógicas. |
| **Cristian** | `chat-server/` | Revisar el WebSocket integrado, Redis Pub/Sub, presencia/typing e idempotencia; ejecutar la prueba pendiente de caída de instancia y reconexión. La publicación RabbitMQ ya está integrada y coordinada con historial/webhooks. |
| **Sergio** | `ms-historial/`, `worker-notificaciones/`, `sistema-externo/`, `web-client/` | Historial, Telegram/webhook, reintentos/DLQ y revisión del cliente web funcional integrado por Rhony. Cerrar la prueba de Telegram con credenciales locales. |

Cada persona puede organizar internamente su módulo con el patrón `controllers → services → repositories`, y los tipos de red en `dto`. No creen imports de paquetes Go entre servicios: cada módulo se compila y ejecuta por separado. Consul comunica instancias por su nombre de servicio; el gateway evita upstreams estáticos.

## Cómo evitar conflictos

- Trabajen dentro de las carpetas asignadas y revisen los contratos antes de cambiar rutas o JSON. Los cambios transversales (Compose, HAProxy, variables o rutas del gateway) se coordinan con Rhony; los cambios dentro de otro módulo se acuerdan con su propietario.
- Cada servicio tiene su propio `go.mod` y `go.sum`: su responsable gestiona sus dependencias ahí. `go.work` es compartido y lo modifica Rhony solo cuando se agrega o elimina un módulo.
- No cambien los prefijos de ruta acordados: `/api/usuarios`, `/api/salas`, `/api/historial` y `/ws`. Coordinen primero cualquier cambio de contrato JSON.
- El evento de `chat.events` es JSON: `eventId`, `tipo`, `sala`, `usuario`, `mensaje`, `fecha` y `notificar`. `tipo` es `mensaje`, `entrada` o `salida`; si falta se interpreta como `mensaje` por compatibilidad. La entrega es persistente; `eventId` se mantiene ante reintentos y se usa para deduplicar en historial/sistema externo. `notificar` proviene de `notificationsActive` de la sala y solo se aplica a mensajes.
- PostgreSQL tiene una base lógica por servicio: `salas_db`, `usuarios_db` y `historial_db`. Al iniciar, `ms-usuarios` importa de forma idempotente los registros existentes bajo `users:username:*` en Redis DB 0. Redis DB 0 sigue disponible para datos efímeros del chat; DB 1 conserva respuestas de idempotencia HTTP y AOF está habilitado. `ms-historial` persiste por `eventId` y solo confirma RabbitMQ después de guardar; `sistema-externo` mantiene su lista de eventos en memoria y puede reenviar eventos nuevos a Discord si se configura `DISCORD_WEBHOOK_URL`. Si Discord falla, responde con error para que el worker reintente y use la DLQ si agota los intentos.
- En WebSocket, el cliente envía `{"type":"message","message":"...","clientMessageId":"uuid"}`. Debe conservar el mismo `clientMessageId` si reintenta el mismo envío; la clave no se debe reutilizar con contenido distinto.

## Integración reciente de `chat-server`

La fuente de verdad integrada es `controllers/chat_controller.go` + `services/chat_service.go` + `services/redis_hub.go` + `services/rabbitmq_publisher.go`. El handler valida que el usuario pertenezca a la sala, usa el contrato WebSocket `type`/`message`/`clientMessageId`, confirma la publicación durable en `chat.events` y difunde a través de Redis. `services.InstanceID()` y `services.Port()` centralizan la identidad/puerto y los TTL de presencia/escritura son constantes compartidas del hub.

Al sincronizar la rama de Cristian aparecieron otra implementación WebSocket y otro cliente Redis (`tipo`/`mensaje`, `ChatHub`/`RedisBroker`). No se dejaron como segundo flujo activo: no publicaban el mensaje a RabbitMQ, no aplicaban el mismo control de membresía/idempotencia y su contrato no coincidía con el cliente web. Mantener ambas rutas habría hecho ambiguo qué servicio es el válido. Si se propone cambiar el contrato, se acuerda primero con Sergio y Rhony y se actualizan juntos cliente, servidor, historial y worker.

**Estado tras la integración:** publicación RabbitMQ y coordinación con historial/webhook están hechas y verificadas por el smoke test. La prueba pendiente de Cristian es detener una instancia con una sesión WebSocket activa, comprobar el estado de Consul y validar reconexión/failover. La web muestra desconexión y permite reconectar al volver a seleccionar la sala; no se afirma reconexión automática.

**Moderación acordada:** `chat-server` puede enviar únicamente el texto de cada mensaje a Gemini antes de publicar/difundir. La política conservadora bloquea solo amenazas directas, acoso/insultos dirigidos y contenido sexual explícito; permite ambigüedades. Si falta `GEMINI_API_KEY` o el proveedor falla, se permite el mensaje (*fail-open*). El receptor local `sistema-externo` se conserva y no se sustituye por Gemini.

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

Consultar los pasos de ejecución y la prueba end-to-end en [`README.md`](./README.md). Ejecuten `.\docker\smoke-test.ps1` contra el Compose actualizado antes de integrar; valida que dos clientes generen entradas y salidas visibles en el historial. No agreguen secretos de Telegram ni `.env` al repositorio.

`docker/postgres/init.sql` solo corre al inicializar un volumen nuevo. Si el volumen PostgreSQL ya existía, creen `historial_db` una vez con el comando documentado en el README; no eliminen el volumen para aplicar este cambio.

## Pendientes de integración

1. **Cristian:** hacer y reportar la prueba real de detener una réplica de chat con una conexión activa, esperar la baja de salud en Consul, verificar el failover de mensajes y reabrir el WebSocket.
2. **Rhony:** repetir `.\docker\smoke-test.ps1` si se modifica gateway, HAProxy, Compose o contratos; hacerlo en un proyecto y puertos aislados para no parar el stack del equipo.
3. **Sergio:** probar Telegram con un bot/grupo de prueba y secretos locales en `.env`; confirmar que historial y webhook reciben el mismo `eventId`. No compartir el token en el repositorio ni en el chat grupal.
4. **Equipo:** probar la persistencia del historial reiniciando `ms-historial`; documentar que el receptor local `sistema-externo` sigue en memoria.
5. **Equipo:** probar la moderación con una clave local Gemini y mensajes sintéticos; revisar falsos positivos. No enviar claves ni mensajes privados en logs o repositorio.
