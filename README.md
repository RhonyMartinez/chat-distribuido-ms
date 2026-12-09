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

PostgreSQL es un único servidor con bases lógicas separadas: `usuarios_db`, `salas_db` y `historial_db`. Todas usan por defecto el usuario y contraseña `unichat` / `unichat`; los servicios conectan al host `postgres:5432` dentro de Compose y el equipo puede conectarse a `localhost:5433`. El contenedor también crea la base inicial `unichat`. `docker/postgres/init.sql` crea las tres bases de los servicios únicamente cuando PostgreSQL inicializa un volumen vacío. Cada microservicio crea o actualiza sus tablas al arrancar. Si conservas un volumen antiguo que no tiene `historial_db`, créala sin borrar el volumen:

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

Este ejemplo usa nombres fijos (`ana` y `estudio`); ejecútalo una sola vez por volumen. Para repetir las pruebas, usa los nombres únicos generados en la guía HU-01/HU-02 o ejecuta el smoke test.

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

## Estado actual y evidencia

El cliente, las APIs, el historial y los servicios distribuidos están integrados. La reconexión automática de HU-09 está implementada: el servidor confirma los heartbeats de aplicación y el cliente conserva la sala, vuelve a abrir el WebSocket por la ruta balanceada y sincroniza eventos recientes. La prueba reproducible de caída está en la sección **HU-09**; no se debe confundir tener la función implementada con haber ejecutado una caída real en cada entorno.

El smoke test acredita flujos automatizados de registro, salas, dos WebSockets, idempotencia e historial. Los ejercicios de TTL, límites de latencia, fallos reales de servicios, Telegram y DLQ requieren la demostración manual indicada más adelante. El receptor `sistema-externo` guarda los eventos en memoria y se vacía al reiniciarse.

La moderación Gemini está integrada en `chat-server` antes de RabbitMQ y del broadcast. La prueba en vivo requiere una clave local en `.env`; no registres ni compartas esa clave. Las pruebas automatizadas usan mensajes sintéticos y no llaman a Google.

## Verificación completa de HU y rúbrica

Esta guía da pasos reproducibles para validar las nueve historias de usuario (HU-01 a HU-09) y los doce renglones de la rúbrica del documento de entrega. Ejecuta los comandos desde la raíz del repositorio y las secciones en orden, en la misma ventana PowerShell, porque reutilizan variables como `$BaseUrl`, `$username` y `$roomName`. Las acciones de detener servicios deben hacerse en un entorno de prueba.

### Preparación y pruebas automatizadas

Si cambiaste código o variables de entorno, reconstruye los servicios afectados. Para aplicar el cliente y el protocolo de heartbeat actuales, reconstruye los tres chat-server y el cliente. Si `HTTP_PORT` no es 8080 en `.env`, cambia `$BaseUrl` en la sección HU-01:

```powershell
docker compose up --build -d chat-server-1 chat-server-2 chat-server-3 web-client
docker compose ps
```

`up --build -d` construye/recrea esas imágenes en segundo plano; `ps` permite comprobar que los contenedores estén activos. Para un arranque completo o cambios en otros servicios, usa `docker compose up --build -d`. No uses `docker compose down -v` en el entorno habitual: `-v` elimina los volúmenes de PostgreSQL y Redis.

El smoke test crea nombres aleatorios y verifica automáticamente registro idempotente, usuarios compartidos entre réplicas, creación/listado de salas, unión, mensajes WebSocket, deduplicación e historial:

```powershell
.\docker\smoke-test.ps1
```

Para validar todos los módulos Go:

```powershell
$modules = @("api-gateway", "chat-server", "ms-usuarios", "ms-salas", "ms-historial", "worker-notificaciones", "sistema-externo")
foreach ($module in $modules) {
  Push-Location $module
  go test ./...
  $result = $LASTEXITCODE
  Pop-Location
  if ($result -ne 0) { throw "Fallaron las pruebas de $module (código $result)." }
}
```

El código de salida distinto de cero detiene la verificación en el primer módulo con fallos. El smoke test deja registros de prueba en las bases persistentes; no elimina datos.

### HU-01 y HU-02: registro, duplicados, creación y unión a salas

Define datos únicos para esta sesión de prueba:

```powershell
$BaseUrl = "http://localhost:8080"
$suffix = [guid]::NewGuid().ToString("N").Substring(0, 10)
$username = "demo-$suffix"
$peerUsername = "peer-$suffix"
$roomName = "sala-$suffix"
$userBody = @{ username = $username } | ConvertTo-Json -Compress
$userKey = [guid]::NewGuid().ToString()
```

Registra al usuario y repite la petición con una **clave nueva** para verificar que un nombre ya existente responde HTTP 409:

```powershell
Invoke-RestMethod -Method Post -Uri "$BaseUrl/api/usuarios" -Headers @{ "Idempotency-Key" = $userKey } -ContentType "application/json" -Body $userBody
try {
  Invoke-RestMethod -Method Post -Uri "$BaseUrl/api/usuarios" -Headers @{ "Idempotency-Key" = [guid]::NewGuid().ToString() } -ContentType "application/json" -Body $userBody -ErrorAction Stop
  throw "Se esperaba HTTP 409 para el nombre duplicado."
} catch {
  if (-not $_.Exception.Response -or [int]$_.Exception.Response.StatusCode -ne 409) { throw }
  "HU-01 OK: el nombre duplicado respondió HTTP 409."
}
```

La clave nueva importa: repetir la misma clave de idempotencia reproduce la respuesta guardada de la primera petición. Registra el segundo usuario y crea una sala:

```powershell
$peerBody = @{ username = $peerUsername } | ConvertTo-Json -Compress
Invoke-RestMethod -Method Post -Uri "$BaseUrl/api/usuarios" -Headers @{ "Idempotency-Key" = [guid]::NewGuid().ToString() } -ContentType "application/json" -Body $peerBody
$roomBody = @{ name = $roomName; notificationsActive = $false } | ConvertTo-Json -Compress
Invoke-RestMethod -Method Post -Uri "$BaseUrl/api/salas" -Headers @{ "Idempotency-Key" = [guid]::NewGuid().ToString() } -ContentType "application/json" -Body $roomBody
Invoke-RestMethod -Uri "$BaseUrl/api/salas"
```

Une ambos usuarios y consulta la membresía persistida:

```powershell
foreach ($member in @($username, $peerUsername)) {
  $body = @{ username = $member } | ConvertTo-Json -Compress
  Invoke-RestMethod -Method Post -Uri "$BaseUrl/api/salas/$roomName/unirse" -Headers @{ "Idempotency-Key" = [guid]::NewGuid().ToString() } -ContentType "application/json" -Body $body
}
Invoke-RestMethod -Uri "$BaseUrl/api/salas/$roomName"
```

La respuesta debe incluir ambos nombres en `members`. En la demostración web, inicia sesión con cada usuario y muestra que la sala figura en las listas de ambos.

### HU-03: mensajes entre instancias de chat

En una terminal, observa las tres instancias con marcas de tiempo:

```powershell
docker compose logs --since 5m --timestamps -f chat-server-1 chat-server-2 chat-server-3
```

Desde dos ventanas o navegadores, entra a `$roomName` con `$username` y `$peerUsername` y envía un mensaje. Busca para el mismo `eventId` una línea `redis_pubsub published` en la instancia que recibió el mensaje y `redis_pubsub received` en otra. La diferencia de tiempo entre ambas debe ser menor a un segundo para demostrar el criterio de la HU.

Para ver canales con clientes conectados:

```powershell
docker compose exec redis redis-cli PUBSUB CHANNELS "chat:sala:*"
```

Para observar eventos de una sala específica, ejecuta en otra terminal y detenlo con Ctrl+C:

```powershell
docker compose exec redis redis-cli SUBSCRIBE "chat:sala:$roomName"
```

`PUBSUB CHANNELS` enumera canales que tienen suscriptores activos; `SUBSCRIBE` muestra los eventos publicados y no consume ni bloquea los mensajes de los demás suscriptores.

### HU-04 y HU-05: presencia y escritura

Con los usuarios registrados en sesión y en la sala, consulta la presencia de uno:

```powershell
docker compose exec redis redis-cli GET "presence:$username"
docker compose exec redis redis-cli TTL "presence:$username"
```

La respuesta normal es `online` y un TTL entre 1 y 30 segundos; el heartbeat de sesión renueva el valor. Cierra sesión o cierra la ventana y repite las consultas: el cliente intenta liberar la clave inmediatamente y el TTL de 30 segundos actúa como respaldo si el navegador no logra hacerlo. `TTL` igual a `-2` significa que la clave ya no existe. Confirma también visualmente que la presencia del otro usuario cambia.

Para la escritura, deja este comando ejecutándose en una terminal, escribe en la sala desde el otro navegador y detenlo con Ctrl+C:

```powershell
docker compose exec redis redis-cli MONITOR | Select-String "typing:"
```

`MONITOR` muestra las operaciones Redis en tiempo real; úsalo solo durante la prueba. Mientras el usuario escribe, consulta la clave:

```powershell
docker compose exec redis redis-cli TTL "typing:${roomName}:$username"
```

El TTL debe estar entre 1 y 3 segundos. En la otra ventana debe aparecer “está escribiendo…” y desaparecer al dejar de teclear (la interfaz lo oculta antes de que venza la clave, si no recibe otra actualización).

### HU-06: historial paginado

Consulta las dos primeras páginas de la sala:

```powershell
Invoke-RestMethod -Uri "$BaseUrl/api/historial/$roomName`?pagina=1&limite=50"
Invoke-RestMethod -Uri "$BaseUrl/api/historial/$roomName`?pagina=2&limite=50"
```

La respuesta incluye `pagina`, `limite`, `total`, `totalPaginas` y `mensajes`; la página 1 muestra los eventos más recientes, hasta 50. Envía más de 50 mensajes si la sala aún no tiene ese volumen, y confirma en la web que **Cargar mensajes anteriores** agrega páginas antiguas sin borrar la conversación visible.

### HU-07 y HU-08: Telegram, webhook externo e idempotencia

Para probar Telegram real, configura `TELEGRAM_BOT_TOKEN` y `TELEGRAM_CHAT_ID` localmente en `.env`, agrega el bot al grupo y recrea el worker para cargar las variables:

```powershell
docker compose up -d --force-recreate worker-notificaciones
```

No imprimas ni compartas el archivo `.env`, el token del bot ni URLs secretas. Activa las notificaciones de la sala de prueba:

```powershell
Invoke-RestMethod -Method Patch -Uri "$BaseUrl/api/salas/$roomName/notificaciones" -ContentType "application/json" -Body '{"notificationsActive":true}'
```

Envía un mensaje desde el cliente. Comprueba que llegue al grupo de Telegram y sigue el procesamiento del worker:

```powershell
docker compose logs --since 5m -f worker-notificaciones
```

Las líneas `destination=webhook ... result=success status=2xx` confirman el `POST` al sistema externo; los eventos `entrada`/`salida` del WebSocket no se reenvían como notificaciones. El endpoint de eventos es interno al Compose; consúltalo desde el propio contenedor:

```powershell
docker compose exec sistema-externo wget -qO- http://127.0.0.1:8080/webhook/events
```

La respuesta debe incluir el mensaje y su `eventId` una sola vez. El receptor externo conserva eventos y deduplicación en memoria, por lo que reiniciarlo los borra.

Para inspeccionar exchange y colas durables:

```powershell
docker compose exec rabbitmq rabbitmqctl list_exchanges name type durable
docker compose exec rabbitmq rabbitmqctl list_queues name durable messages_ready messages_unacknowledged arguments
```

Debe aparecer el exchange `chat.events`, `q.historial`, `q.notificaciones` y `q.notificaciones.dlq`. Para demostrar que la cola de notificaciones sobrevive a la caída del worker, detenlo, envía un mensaje, consulta `messages_ready`, y vuelve a iniciarlo:

```powershell
docker compose stop worker-notificaciones
# Envía un mensaje desde la sala en el navegador.
docker compose exec rabbitmq rabbitmqctl list_queues name messages_ready messages_unacknowledged
docker compose start worker-notificaciones
```

La cantidad lista en `q.notificaciones` debe aumentar mientras el worker está detenido y disminuir al reanudarlo. Para verificar la DLQ, haz una prueba aislada: detén `sistema-externo`, envía un mensaje, espera a que el worker agote `WEBHOOK_MAX_INTENTOS` y consulta `q.notificaciones.dlq`. El mensaje queda en DLQ; restaurar el receptor no lo reprocesa automáticamente. No hagas esta prueba en una demostración que dependa de Telegram o del receptor externo.

### HU-09: reconexión automática ante caída

Reconstruye cliente y servidores antes de la prueba; el servidor confirma los heartbeats de aplicación y el cliente vuelve a conectar si la conexión se cierra o deja de responder:

```powershell
docker compose up --build -d chat-server-1 chat-server-2 chat-server-3 web-client
docker compose logs --since 5m --timestamps chat-server-1 chat-server-2 chat-server-3
```

En el navegador entra a una sala y deja la conversación abierta. En los logs localiza qué `chat-server` registró `websocket connected` para ese usuario; detén **esa** instancia:

```powershell
docker compose stop chat-server-1
```

Sustituye `chat-server-1` por la instancia que realmente atendía la conexión. Sin recargar ni volver a seleccionar la sala, el estado debe pasar por “Reconectando…” y regresar a “En vivo”; la conversación visible permanece y el historial reciente se sincroniza. Envía otro mensaje para confirmar que el socket está activo. Los siguientes comandos muestran que Consul deja de anunciar la instancia detenida y permiten restaurarla:

```powershell
Invoke-RestMethod "http://localhost:8500/v1/health/service/chat-server?passing" | ConvertTo-Json -Depth 6
docker compose start chat-server-1
```

Repite con una conexión que esté atendida por cada réplica. Para comprobar la caída de un Gateway, deja sesiones activas, detén un Gateway y verifica que HAProxy marque esa instancia como caída y que las conexiones afectadas vuelvan a “En vivo” sin intervención:

```powershell
docker compose stop api-gateway-1
Invoke-RestMethod "$BaseUrl/health"
docker compose start api-gateway-1
```

Si la sesión WebSocket probada estaba conectada al otro Gateway, esa conexión no se interrumpirá; verifica las estadísticas de HAProxy o repite con una conexión que sí usara el Gateway detenido.

### Comprobación de los criterios de la rúbrica

| # / peso | Criterio | Cómo comprobarlo y qué evidencia guardar |
|---|---|---|
| 1 — 15 % | Tres chat-server y Redis Pub/Sub | HU-03: dos clientes, logs `published`/`received` con el mismo `eventId` en instancias diferentes y diferencia menor a 1 s. |
| 2 — 5 % | Redis como broker externo | `docker compose ps redis` muestra el contenedor independiente; `PUBSUB CHANNELS` y `SUBSCRIBE` muestran el canal `chat:sala:<id>`. |
| 3 — 10 % | TTL de presencia | HU-04: `GET`/`TTL presence:<usuario>`, renovación hasta 30 s y cambio visual al cerrar sesión o expirar. |
| 4 — 5 % | TTL de escritura | HU-05: indicador visible en el segundo navegador, clave con TTL máximo de 3 s y desaparición automática. |
| 5 — 10 % | RabbitMQ, colas durables y worker | HU-07/08: lista de exchanges/colas; detener el worker, mostrar `messages_ready` en `q.notificaciones` y comprobar que baja al reiniciarlo. |
| 6 — 10 % | Telegram, webhooks, reintentos, DLQ e idempotencia | HU-07/08: mensaje de una sala con notificaciones activas llega a Telegram y al evento externo una vez; logs de reintento y prueba aislada de DLQ. |
| 7 — 10 % | Gateway, microservicios y bases | Comprueba `/api/usuarios`, `/api/salas`, `/api/historial` y `/ws` con las pruebas anteriores. Lista las bases PostgreSQL con el comando siguiente. La implementación usa tres bases lógicas persistentes en un servidor PostgreSQL común; la frase de la rúbrica “en RAM” no describe este diseño y debe aclararse con el docente. |
| 8 — 7 % | Balanceo HAProxy antes de los Gateways | Abre <http://localhost:8404/stats>, genera peticiones y observa los contadores de `gateway1`/`gateway2`; detén uno y demuestra que el otro sigue atendiendo. |
| 9 — 8 % | Balanceo interno del Gateway | Repite consultas a usuarios y observa `.instance`; detén una réplica y, cuando Consul la quite de las sanas, confirma que la restante responde. |
| 10 — 5 % | Despliegue Compose desde cero | Usa el proyecto aislado de la sección siguiente; `ps` debe mostrar los 17 servicios y el smoke test debe pasar. |
| 11 — 10 % | Registro, sala, unión, chat e historial | HU-01, HU-02, HU-03 y HU-06: recorre el flujo completo desde dos navegadores y complementa con `docker/smoke-test.ps1`. |
| 12 — 5 % | Sustentación individual | No es automatizable: cada persona explica su servicio, sus contratos y el recorrido HAProxy → Gateway → servicio → Redis/RabbitMQ/PostgreSQL. |

Para demostrar el balanceo antes del Gateway, lanza varias peticiones y compara los contadores en `/stats`:

```powershell
1..20 | ForEach-Object { Invoke-RestMethod "$BaseUrl/health" | Out-Null }
```

Para demostrar el balanceo dentro del Gateway, el usuario debe existir:

```powershell
1..16 | ForEach-Object {
  (Invoke-RestMethod "$BaseUrl/api/usuarios/$username").instance
}
```

Los resultados deben incluir `ms-usuarios-1` y `ms-usuarios-2`. Para mostrar las bases y sus nombres:

```powershell
docker compose exec postgres psql -U unichat -d postgres -c "\l"
```

Los criterios de balanceo se prueban después de detener **una sola** réplica:

```powershell
docker compose stop api-gateway-1
1..5 | ForEach-Object { Invoke-RestMethod "$BaseUrl/health" | Out-Null }
docker compose start api-gateway-1

docker compose stop ms-usuarios-1
Invoke-RestMethod "http://localhost:8500/v1/health/service/ms-usuarios?passing" | ConvertTo-Json -Depth 5
1..5 | ForEach-Object { (Invoke-RestMethod "$BaseUrl/api/usuarios/$username").instance }
docker compose start ms-usuarios-1
```

Los endpoints de Consul con `?passing` muestran solo instancias saludables. Espera a que la réplica detenida desaparezca antes de concluir que el tráfico se balancea solo entre las sanas.

### Criterio 10: Compose limpio en un proyecto aislado

Para comprobar un primer arranque sin tocar contenedores ni bases del proyecto normal, asigna un nombre nuevo y puertos propios. Ejecuta todo este bloque en la misma ventana PowerShell:

```powershell
$Project = "unichat-rubrica-$([guid]::NewGuid().ToString('N').Substring(0, 8))"
$env:HTTP_PORT = "18081"
$env:HAPROXY_STATS_PORT = "18404"
$env:CONSUL_PORT = "18500"
$env:POSTGRES_PORT = "5434"
$env:RABBITMQ_MANAGEMENT_PORT = "18672"
docker compose -p $Project config
docker compose -p $Project up --build -d
docker compose -p $Project ps
$ready = $false
for ($attempt = 0; $attempt -lt 30; $attempt++) {
  try {
    Invoke-RestMethod -Uri "http://localhost:18081/health" -TimeoutSec 2 | Out-Null
    $ready = $true
    break
  } catch {
    Start-Sleep -Seconds 2
  }
}
if (-not $ready) { throw "El Gateway no estuvo listo después de 60 segundos." }
powershell -NoProfile -ExecutionPolicy Bypass -File .\docker\smoke-test.ps1 -BaseUrl http://localhost:18081
```

`config` valida la configuración renderizada; `up` crea el proyecto con volúmenes separados; `ps` permite ver los 17 servicios; el bucle espera hasta 60 segundos a que responda el Gateway; el smoke test recorre el flujo de aplicación contra el puerto aislado. Para detenerlo conservando sus datos:

```powershell
docker compose -p $Project down
```

Solo si confirmas que `$Project` es el nombre aleatorio de esta prueba y quieres borrar **sus** bases de datos, puedes usar `docker compose -p $Project down -v`. No uses `-v` con el proyecto habitual.

### Alcance y límites que deben exponerse

- La rúbrica dice en su introducción que hay once criterios, pero su tabla enumera doce y sus pesos suman 100 %. Este README conserva los doce renglones numerados de la tabla; confirma la discrepancia con el docente.
- La especificación menciona una base “en RAM” por servicio; el proyecto usa PostgreSQL persistente con tres bases lógicas independientes en un servidor compartido.
- La descripción de despliegue habla de 15 contenedores propios más las bases, mientras Compose define 17 servicios contando `web-client` y PostgreSQL. Aclara con el docente cómo contabilizarlos.
- `sistema-externo` conserva eventos en memoria y los pierde al reiniciarse.
- El smoke test no sustituye la demostración en vivo de Pub/Sub entre instancias concretas, el umbral de 1 s, presencia/escritura, Telegram real, DLQ, caídas de Gateway/chat-server ni sustentación individual.
- Los tokens de Telegram, Gemini y Discord son secretos: se configuran solo en `.env`, no se muestran en capturas o logs ni se suben al repositorio.
