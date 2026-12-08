# Guía de trabajo en equipo — UniChat

## Estructura acordada

Se adopta el patrón del proyecto de referencia: cada componente Go es una aplicación independiente, con su propio `main.go` y `go.mod`; los servicios de negocio separan `controllers`, `services`, `repositories`, `entities` y `dto`. El gateway organiza rutas, discovery y proxy. HAProxy balancea entre dos gateways; Consul permite que estos descubran y balanceen instancias saludables. Redis, RabbitMQ y el cliente web se declaran en el Compose raíz.

El flujo base está integrado: la web usa HTTP y WebSocket; `chat-server` distribuye en vivo por Redis Pub/Sub y publica eventos persistentes en RabbitMQ; historial y worker consumen el mismo contrato. La propiedad por carpetas sigue siendo útil para revisar y evolucionar el código, pero los cambios de integración se coordinan entre propietarios.

## Reparto por carpetas

| Integrante | Carpetas de propiedad exclusiva | Entregables principales |
| --- | --- | --- |
| **Rhony** | `api-gateway/`, `docker/`, `docker-compose.yml`, `go.work`, `README.md`, `.env.example` | HAProxy, dos gateways, discovery/balanceo Consul, Compose y pruebas de integración. Coordina cambios transversales. |
| **Jonatan** | `ms-usuarios/`, `ms-salas/` | Registro/consulta; salas, miembros y preferencia `notificationsActive`. Revisar el almacenamiento compartido de usuarios en Redis añadido para consistencia entre réplicas. |
| **Cristian** | `chat-server/` | WebSocket, Redis Pub/Sub, presencia/typing, idempotencia por `clientMessageId` y eventos persistentes RabbitMQ. Revisar la integración y los casos de reintento. |
| **Sergio** | `ms-historial/`, `worker-notificaciones/`, `sistema-externo/`, `web-client/` | Historial, Telegram/webhook, reintentos/DLQ y revisión del cliente web funcional integrado por Rhony. Cerrar la prueba de Telegram con credenciales locales. |

Cada persona puede organizar internamente su módulo con el patrón `controllers → services → repositories`, y los tipos de red en `dto`. No creen imports de paquetes Go entre servicios: cada módulo se compila y ejecuta por separado. Consul comunica instancias por su nombre de servicio; el gateway evita upstreams estáticos.

## Cómo evitar conflictos

- Trabajen dentro de las carpetas asignadas y revisen los contratos antes de cambiar rutas o JSON. Los cambios transversales (Compose, HAProxy, variables o rutas del gateway) se coordinan con Rhony; los cambios dentro de otro módulo se acuerdan con su propietario.
- Cada servicio tiene su propio `go.mod` y `go.sum`: su responsable gestiona sus dependencias ahí. `go.work` es compartido y lo modifica Rhony solo cuando se agrega o elimina un módulo.
- No cambien los prefijos de ruta acordados: `/api/usuarios`, `/api/salas`, `/api/historial` y `/ws`. Coordinen primero cualquier cambio de contrato JSON.
- El evento de `chat.events` es JSON: `eventId`, `sala`, `usuario`, `mensaje`, `fecha` y `notificar`. La entrega es persistente; `eventId` se mantiene ante reintentos y se usa para deduplicar en historial/sistema externo. `notificar` proviene de `notificationsActive` de la sala.
- Redis DB 0 comparte usuarios y datos efímeros del chat; Redis DB 1 guarda respuestas de idempotencia HTTP. Redis usa AOF en Compose. Salas, historial y eventos de `sistema-externo` siguen en memoria y se pierden al reiniciar esos servicios.
- En WebSocket, el cliente envía `{"type":"message","message":"...","clientMessageId":"uuid"}`. Debe conservar el mismo `clientMessageId` si reintenta el mismo envío; la clave no se debe reutilizar con contenido distinto.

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

Consultar los pasos de ejecución y la prueba end-to-end en [`README.md`](./README.md). Ejecuten `.\docker\smoke-test.ps1` contra el Compose actualizado antes de integrar. No agreguen secretos de Telegram ni `.env` al repositorio.

## Pendientes de integración

1. Levantar Compose en un proyecto aislado y comprobar HAProxy → dos gateways → Consul, el cliente web, el flujo WebSocket → RabbitMQ → historial y el worker de notificaciones.
2. Revisar el smoke test y ajustar cualquier contrato discrepante entre ramas; los módulos Go ya tienen pruebas unitarias que deben pasar con `go test ./...`.
3. Probar Telegram con un bot/grupo de prueba usando secretos locales en `.env`; nunca compartir el token en el repositorio ni en el chat grupal.
4. Acordar si la rúbrica requiere persistencia de salas e historial tras reinicios. No describir servicios en memoria como altamente disponibles.
5. Antes de integrar Gemini u otro moderador externo, acordar privacidad, falsos positivos y política ante fallos; la moderación debe preceder a RabbitMQ y al broadcast WebSocket.
