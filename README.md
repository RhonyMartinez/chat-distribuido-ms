# UniChat distribuido

Chat distribuido por salas construido como aplicaciones Go independientes. HAProxy sirve el cliente web y reparte API/WebSocket entre dos API Gateways; cada gateway descubre instancias saludables mediante Consul y las balancea del lado del cliente.

## Arquitectura

```text
Cliente web (http://localhost:8080)
        │
        ▼
HAProxy :8080 ── estadísticas :8404
        │
        ├── /, assets ─────────────── web-client
        └── /api, /ws ── api-gateway-1 / 2 ── Consul
                                             ├── ms-usuarios-1 / 2
                                             ├── ms-salas
                                             ├── ms-historial
                                             └── chat-server-1 / 2 / 3
                                                       │
                                       Redis Pub/Sub + idempotencia
                                       RabbitMQ durable exchange/queues
                                                       │
                                              worker-notificaciones
                                                ├── Bot API Telegram
                                                └── sistema-externo
```

Cada servicio tiene su propio módulo Go. Los servicios de negocio siguen capas de controladores, servicios, repositorios, entidades y DTO; el gateway separa configuración de rutas, proxy y controladores. El archivo [`GUIA-EQUIPO.md`](./GUIA-EQUIPO.md) define los límites de propiedad del código.

## Estructura

```text
├── api-gateway/             Rutas, proxy y balanceo interno
├── chat-server/             WebSocket, presencia, Pub/Sub y publicación de eventos
├── ms-usuarios/             Registro y consulta de usuarios
├── ms-salas/                Creación, listado y unión a salas
├── ms-historial/            Consumo de eventos e historial paginado en PostgreSQL
├── worker-notificaciones/   Consumo RabbitMQ, reintentos, DLQ y Telegram opcional
├── sistema-externo/         Receptor de webhooks deduplicados por eventId
├── web-client/              Cliente web adaptable para registro, salas y chat
├── docker/                  Configuración de HAProxy y Dockerfile común
├── docker-compose.yml       Topología de servicios e infraestructura
└── go.work                  Workspace local para los módulos Go
```

## Requisitos

- Go 1.24 o superior.
- Docker Desktop con Docker Compose.
- Para notificaciones reales, token de bot y chat de Telegram.

## Ejecutar todo

1. Copiar las variables de ejemplo:

   ```powershell
   Copy-Item .env.example .env
   ```

2. Validar Compose y preparar las dependencias de mensajería:

   ```powershell
   docker compose config
   docker compose up -d redis rabbitmq
   docker compose ps
   ```

   Redis y RabbitMQ tienen healthchecks; los servicios dependientes esperan a que estén saludables. RabbitMQ puede tardar unos 30 segundos. Cuando ambos estén saludables, levanta el resto:

   ```powershell
   docker compose up --build -d
   ```

3. Abrir:

   - Aplicación web y API de entrada: <http://localhost:8080> (puerto configurable con `HTTP_PORT` en `.env`; por defecto `8080`)
   - Estadísticas de HAProxy: <http://localhost:8404/stats> (puerto configurable con `HAPROXY_STATS_PORT` en `.env`; por defecto `8404`)
   - RabbitMQ Management: <http://localhost:15672> (`unichat` / `unichat`)

Detener los contenedores con `docker compose down`.

El worker permite ajustar los reintentos del webhook desde `.env`: `WEBHOOK_MAX_INTENTOS` (4), `WEBHOOK_BACKOFF_MS` (1000) y `WEBHOOK_TIMEOUT_MS` (5000). Los valores se pasan al contenedor desde Compose.

El sistema externo puede reenviar los eventos a un canal de Discord mediante un webhook entrante gratuito. Crea el webhook desde los ajustes del canal de Discord (Integraciones → Webhooks), guarda su URL en `DISCORD_WEBHOOK_URL` dentro de `.env` y reconstruye `sistema-externo`. No reemplaces `EXTERNAL_WEBHOOK_URL`: el worker sigue enviando primero al servicio local, que conserva la deduplicación por `eventId` y la vista de eventos. Si Discord no acepta el evento, el servicio responde con error para activar los reintentos y la DLQ del worker. La URL del webhook es secreta; no la compartas ni la subas al repositorio. Sin `DISCORD_WEBHOOK_URL`, el receptor local funciona como antes, sin enviar a Discord.

El historial muestra los 50 eventos más recientes al abrir una sala y permite cargar páginas anteriores desde el botón sobre la conversación. La API acepta `pagina` y `limite` en `GET /api/historial/{sala}` (límite máximo 100). En tiempo real, Redis Pub/Sub usa el canal `chat:sala:{sala}`; las claves `presence:{usuario}` y `typing:{sala}:{usuario}` tienen TTL de 30 y 3 segundos, respectivamente. `ms-usuarios` crea y renueva la presencia al reclamar la sesión al iniciar sesión y la elimina al liberarla. Los chat-server leen ese estado y lo difunden a las salas cada segundo; cada nueva conexión también recibe una instantánea inicial completa, aunque la presencia no haya cambiado, para que las vistas nuevas muestren correctamente a todos los usuarios en línea. Los logs registran la instancia que publicó y recibió cada mensaje.

La moderación de mensajes es opcional y usa Gemini antes de publicar en RabbitMQ o difundir por WebSocket. Para activarla, configura `GEMINI_API_KEY` en `.env`; `GEMINI_MODEL` usa `gemini-4-neon` por defecto. Solo se envía el texto del mensaje, sin sala, usuario ni `eventId`. Se bloquean únicamente amenazas directas, acoso/insultos dirigidos y contenido sexual explícito; los casos ambiguos se permiten. Si falta la clave o Gemini falla, el chat funciona en modo *fail-open* y permite el mensaje. Los mensajes de historial se guardan en la base lógica PostgreSQL `historial_db`.

`docker/postgres/init.sql` crea `historial_db` al inicializar un volumen PostgreSQL nuevo. Si ya tenías un volumen creado antes de este cambio, crea la base una sola vez (sin borrar ni recrear el volumen):

```powershell
$databaseExists = docker compose exec -T postgres psql -U unichat -d postgres -tAc "SELECT 1 FROM pg_database WHERE datname = 'historial_db';"
if ($LASTEXITCODE -ne 0) { throw "No se pudo consultar PostgreSQL." }
if ((@($databaseExists) -join "").Trim() -ne "1") {
  docker compose exec -T postgres psql -U unichat -d postgres -c "CREATE DATABASE historial_db;"
}
```

## Ejecución de un módulo fuera de Docker

Cada módulo puede ejecutarse por separado. Por ejemplo:

```powershell
Set-Location .\ms-usuarios
go test ./...
go run .
```

En ejecución local, configure `PORT` si el puerto `8080` está ocupado y `CONSUL_ADDR`/`CONSUL_SERVICE_ADDRESS` para registrar servicios y gateways. El chat usa `ROOMS_SERVICE_URL` para consultar la sala y necesita Redis y RabbitMQ disponibles; ejecutar solo `go run .` no levanta esas dependencias.

La prueba de integración PostgreSQL de `ms-historial` se ejecuta si se define `MS_HISTORIAL_TEST_DATABASE_URL`; sin esa variable, Go la marca como omitida:

```powershell
Set-Location .\ms-historial
$env:MS_HISTORIAL_TEST_DATABASE_URL = "postgres://unichat:unichat@localhost:5433/historial_db?sslmode=disable"
go test -work ./repositories -run TestPostgresMessageRepositoryPersistsDeduplicatesAndPages
```

## Pruebas iniciales

Con Compose arriba:

```powershell
Invoke-RestMethod http://localhost:8080/health
$userKey = [guid]::NewGuid().ToString()
Invoke-RestMethod -Method Post -Uri http://localhost:8080/api/usuarios -Headers @{ 'Idempotency-Key' = $userKey } -ContentType 'application/json' -Body '{"username":"ana"}'
Invoke-RestMethod http://localhost:8080/api/usuarios/ana
$roomKey = [guid]::NewGuid().ToString()
Invoke-RestMethod -Method Post -Uri http://localhost:8080/api/salas -Headers @{ 'Idempotency-Key' = $roomKey } -ContentType 'application/json' -Body '{"name":"estudio"}'
Invoke-RestMethod http://localhost:8080/api/salas
$joinKey = [guid]::NewGuid().ToString()
Invoke-RestMethod -Method Post -Uri http://localhost:8080/api/salas/estudio/unirse -Headers @{ 'Idempotency-Key' = $joinKey } -ContentType 'application/json' -Body '{"username":"ana"}'
```

Los POST de registro de usuario, creación de sala y unión a sala requieren `Idempotency-Key`. Genera una clave nueva por operación lógica y reutiliza la misma clave si reintentas exactamente la misma petición. Redis conserva la respuesta durante 24 horas y la comparte entre instancias; cambiar el cuerpo o la ruta manteniendo la clave devuelve `409 Conflict`, y un reintento mientras la primera petición sigue en curso también recibe `409` con `Retry-After`. Si Redis no está disponible, el servicio responde `503` sin ejecutar el POST. Los usuarios, salas y mensajes de historial se guardan en sus bases PostgreSQL (`usuarios_db`, `salas_db`, `historial_db`); los registros heredados de Redis DB 0 se importan al arrancar. Redis DB 1 guarda idempotencia, y Redis sigue atendiendo Pub/Sub y estado efímero. Redis mantiene AOF en el volumen `redis_data`; el servicio externo continúa deduplicando sus webhooks mediante `eventId`.

Para verificar automáticamente registro compartido entre solicitudes, salas, notificaciones, WebSocket, reintentos idempotentes y llegada del mensaje al historial, ejecuta desde PowerShell con Compose actualizado:

```powershell
.\docker\smoke-test.ps1
```

El script crea usuarios y una sala de prueba con nombres aleatorios, conecta dos clientes WebSocket, reenvía el mismo `clientMessageId` y comprueba la entrega entre conexiones, un único registro del mensaje y los dos eventos de entrada/salida en historial. Los eventos `entrada` y `salida` reflejan conexiones WebSocket, no el alta/baja permanente de miembros. Se muestran como avisos del sistema en el cliente y no generan notificaciones externas. Los nombres de prueba quedan en PostgreSQL (`usuarios_db`), la sala en `salas_db` y el historial en `historial_db`.

## Estado de implementación

La aplicación tiene un cliente web funcional servido por HAProxy; registro, creación/listado/unión a salas, preferencia de notificaciones, chat WebSocket, presencia/escritura e historial paginado están conectados a los endpoints actuales. El cliente muestra los eventos `entrada`/`salida` en el historial y en tiempo real. El gateway obtiene instancias saludables de Consul; HAProxy continúa haciendo el balanceo de entrada entre dos gateways.

El servidor de chat publica eventos JSON persistentes en el exchange durable `chat.events`, confirma su publicación en RabbitMQ y reenvía los mensajes por Redis Pub/Sub. Los `clientMessageId` se guardan en Redis por 24 horas y reutilizan el mismo `eventId`; una repetición de un mensaje ya publicado no vuelve a publicarlo ni a difundirlo. La reserva pendiente se conserva para poder reintentar si RabbitMQ rechaza la publicación inicial.

El registro de usuarios está compartido por ambas instancias mediante PostgreSQL (`usuarios_db`) y el middleware de idempotencia usa Redis DB 1. El formulario separa registro e inicio de sesión: un nombre existente responde `409 Conflict` al registrarse; para volver a entrar, se usa el modo de inicio de sesión. Redis mantiene un arrendamiento por usuario: una sola sesión puede estar activa a la vez y se renueva cada 10 segundos. Ese arrendamiento controla también `presence:{usuario}` con TTL de 30 segundos. Al cerrar o navegar fuera de la página, el cliente intenta liberar la sesión y la presencia inmediatamente con una solicitud `keepalive`; el TTL queda como respaldo si el navegador se cierra abruptamente o la solicitud no alcanza a enviarse. Al iniciar, los registros heredados de Redis DB 0 se importan de forma idempotente a PostgreSQL; las nuevas altas se escriben directamente allí. Redis mantiene AOF en el volumen `redis_data` y sigue en uso para Pub/Sub y estado efímero del chat. Las salas y sus miembros se guardan en `salas_db`; `historial_db` persiste mensajes y eventos de entrada/salida de WebSocket, deduplicados por `eventId`; RabbitMQ confirma el evento después de persistirlo. El receptor `sistema-externo` sigue guardando eventos en memoria. La moderación Gemini es opcional y *fail-open*; Telegram requiere credenciales de bot y grupo configuradas solo en `.env`.

El Compose completo define 17 contenedores, incluido PostgreSQL. La prueba automatizada `docker/smoke-test.ps1` recorre registro, creación y unión, abre dos WebSockets, reenvía el mismo `clientMessageId` y verifica la entrega y deduplicación en historial. Se ejecutó contra un proyecto Compose aislado con puertos propios: pasaron el registro compartido entre ambas réplicas, WebSocket, idempotencia, historial y entrega del webhook; también se probó registro/creación/envío desde navegador. El stack de prueba se retiró y el Compose de desarrollo quedó intacto. Esto valida el flujo entre dos conexiones, pero todavía no reemplaza la prueba de detener una instancia específica durante una sesión.

Las credenciales de RabbitMQ del Compose son solo para desarrollo local. No guardes tokens reales en el repositorio; `.env` está ignorado por Git.

## Siguientes pasos del equipo

1. **Rhony — `docker/`, `docker-compose.yml`, `api-gateway/`:** mantener la demo HAProxy → dos gateways → Consul y coordinar cambios transversales. La prueba aislada descrita arriba ya pasó.
2. **Cristian — `chat-server/`:** revisar la implementación WebSocket/RabbitMQ integrada y ejecutar la prueba pendiente de detener una instancia mientras hay clientes conectados; confirmar su salida de Consul, la reconexión y la entrega posterior.
3. **Jonatan — `ms-usuarios/`, `ms-salas/`:** ambos servicios ya persisten en sus bases PostgreSQL (`usuarios_db`, `salas_db`). Redis DB 1 permanece para idempotencia y Redis Pub/Sub para el chat.
4. **Sergio — `ms-historial/`, `worker-notificaciones/`, `sistema-externo/`, `web-client/`:** revisar el cliente web integrado y cerrar la prueba de Telegram con credenciales locales. El cliente es un prototipo funcional que puede pulirse visualmente.
5. **Equipo:** coordinar cualquier ajuste de contrato entre ramas; publicación de eventos y entrega a historial/webhook ya se comprobaron en el smoke test. El historial ahora persiste en PostgreSQL; el receptor local `sistema-externo` aún es volátil. Validar moderación con una clave local de Gemini y mensajes sintéticos.

Para ensayar la caída sin tocar el Compose de desarrollo, crea un proyecto aislado con puertos propios:

```powershell
$env:HTTP_PORT = "18081"
$env:HAPROXY_STATS_PORT = "18404"
$env:CONSUL_PORT = "18500"
$env:RABBITMQ_MANAGEMENT_PORT = "18672"
docker compose -p unichat-reconnect up --build -d
```

Abre <http://localhost:18081>, conecta una sala y detén solo una instancia con `docker compose -p unichat-reconnect stop chat-server-1`. Espera a que Consul la quite de las instancias sanas (`http://localhost:18500/v1/health/service/chat-server?passing`): el cliente debe reconectarse automáticamente, conservar la sala y el historial visible, y volver al estado “En vivo”. Envía un mensaje nuevo para confirmar que el chat sigue funcionando. Repite con las otras instancias si la conexión activa no estaba en la detenida. Reinicia el servicio con `docker compose -p unichat-reconnect start chat-server-1`. Al acabar, limpia únicamente ese stack con `docker compose -p unichat-reconnect down -v`.

La moderación Gemini está integrada en `chat-server` antes de RabbitMQ y del broadcast. La prueba en vivo requiere una clave local en `.env`; no registres ni compartas esa clave. Las pruebas automatizadas usan mensajes sintéticos y no llaman a Google.
