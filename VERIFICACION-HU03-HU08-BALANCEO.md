# Verificación de HU-03 a HU-08 y balanceo

## Resumen

| Requisito | Estado | Dónde está implementado |
|---|---|---|
| HU-03: mensajes entre instancias con Redis Pub/Sub | Implementado y probado: los logs mostraron una instancia publicadora y otra receptora para el mismo `eventId`. | [redis_hub.go](./chat-server/services/redis_hub.go), [chat_service.go](./chat-server/services/chat_service.go), [chat_controller.go](./chat-server/controllers/chat_controller.go) |
| HU-04: presencia con TTL de 30 s | La sesión de usuario crea y renueva `presence:{usuario}` al iniciar sesión y la elimina al cerrar sesión. Los chat-server leen ese estado y lo notifican a las salas activas. | [redis_user_session_repository.go](./ms-usuarios/repositories/redis_user_session_repository.go), [usuario_controller.go](./ms-usuarios/controllers/usuario_controller.go), [redis_hub.go](./chat-server/services/redis_hub.go), [chat_controller.go](./chat-server/controllers/chat_controller.go), [app.js](./web-client/app.js) |
| HU-05: indicador escribiendo con TTL de 3 s | Implementado. La clave se renueva al escribir; el cliente oculta el indicador si no recibe otra actualización. | [redis_hub.go](./chat-server/services/redis_hub.go), [chat_controller.go](./chat-server/controllers/chat_controller.go), [app.js](./web-client/app.js) |
| HU-06: historial paginado de 50 | Implementado en API y cliente. La interfaz carga 50 eventos recientes y ofrece páginas anteriores. | [historial_controller.go](./ms-historial/controllers/historial_controller.go), [postgres_message_repository.go](./ms-historial/repositories/postgres_message_repository.go), [app.js](./web-client/app.js), [index.html](./web-client/index.html) |
| HU-08: worker envía `POST /webhook` | Implementado. El worker consume `q.notificaciones` y envía el evento al URL interno del sistema externo. | [rabbitmq_consumer.go](./worker-notificaciones/services/rabbitmq_consumer.go), [webhook_processor.go](./worker-notificaciones/services/webhook_processor.go), [docker-compose.yml](./docker-compose.yml) |
| Balanceo externo HAProxy | Configurado entre dos API Gateways; estadísticas expuestas en `/stats`. | [haproxy.cfg](./docker/haproxy.cfg), [docker-compose.yml](./docker-compose.yml) |
| Balanceo interno del API Gateway | Configurado con descubrimiento Consul y round-robin por servicio. | [balanceador.go](./api-gateway/consul/balanceador.go), [service_proxy_controller.go](./api-gateway/controllers/service_proxy_controller.go) |

## Cómo se conectan los usuarios a los chat-server

El cliente abre un WebSocket en `/ws` al entrar a una sala. HAProxy deriva esa ruta a un API Gateway; ese Gateway pide a su balanceador de Consul una instancia sana de `chat-server`. La conexión WebSocket permanece atendida por la instancia elegida mientras siga abierta; no se asigna al usuario a un servidor de forma permanente.

La presencia representa que el usuario tiene una sesión iniciada, aunque todavía no haya abierto una sala. Al reclamar la sesión, `ms-usuarios` establece `presence:{usuario}` con valor `online` y TTL de 30 segundos; el heartbeat HTTP de la sesión la renueva cada 10 segundos. Al cerrar sesión, el mismo propietario elimina atómicamente el arrendamiento y la presencia. Si el navegador se cierra abruptamente, ambas claves expiran por TTL. Los `chat-server` no escriben ni eliminan esta clave: cada conexión de sala consulta la presencia de sus integrantes y difunde los cambios detectados, incluso si quien inicia sesión aún no entró a una sala. Además, publica una instantánea inicial completa al conectar cada WebSocket; así, una vista recién abierta conoce la presencia actual aunque no haya ocurrido un cambio nuevo. Para observarla:

```powershell
docker compose exec redis redis-cli GET "presence:ana"
docker compose exec redis redis-cli TTL "presence:ana"
```

Reemplaza `ana` por el usuario conectado. Debe devolver `online` y un TTL entre 1 y 30. Al cerrar sesión, la clave se elimina (`TTL -2`). La clave `ms-usuarios:active-session:ana` usa el mismo TTL y evita que una sesión diferente borre la presencia del propietario actual.

## Dónde aparecen los canales Redis

Los canales no se crean mediante una migración ni se guardan como claves permanentes. Redis los maneja al ejecutar `SUBSCRIBE` o `PUBLISH`. El código usa `chat:sala:{id-de-sala}`: cada chat-server se suscribe al aceptar un WebSocket y publica en ese mismo canal cuando acepta un mensaje.

Para ver canales con suscriptores activos:

```powershell
docker compose exec redis redis-cli PUBSUB CHANNELS "chat:sala:*"
```

Para escuchar eventos de una sala desde otra consola:

```powershell
docker compose exec redis redis-cli SUBSCRIBE "chat:sala:ID_DE_SALA"
```

El suscriptor de diagnóstico recibe los eventos, pero no los consume de forma exclusiva: Redis Pub/Sub entrega una copia a cada suscriptor.

## Claves TTL

| Clave | Valor | TTL | Comportamiento |
|---|---|---:|---|
| `ms-usuarios:active-session:{usuario}` | Identificador de la sesión del navegador | 30 s | Una sola sesión es propietaria; el heartbeat HTTP renueva el arrendamiento cada 10 s. Logout y `pagehide` liberan la clave; el TTL cubre cierres abruptos. |
| `presence:{usuario}` | `online` | 30 s | Se crea/renueva al iniciar o mantener la sesión y se elimina al liberarla. Los sockets de sala la consultan cada segundo y difunden cambios a los demás integrantes. Redis mantiene `presence:room-members:{sala}` para reconciliar usuarios de la sala. |
| `typing:{sala}:{usuario}` | `1` | 3 s | Se renueva al escribir; el navegador borra el indicador cuando deja de recibir eventos. |

Para comprobar la operación de escritura en Redis, abre otra terminal antes de escribir en la sala:

```powershell
docker compose exec redis redis-cli MONITOR | Select-String "typing:"
```

Mientras el comando está activo, escribe en el chat. Debe aparecer un `SET` de `typing:{sala}:{usuario}` con expiración de 3 segundos. `MONITOR` observa operaciones de Redis en tiempo real; detenlo con Ctrl+C. Como alternativa, consulta `TTL "typing:ID_DE_SALA:ana"` inmediatamente después de empezar a escribir: el valor debe estar entre 1 y 3 y luego llegar a `-2` si no se renueva.

## Cómo probar HU-03 y ver las instancias

1. En una terminal, sigue los logs:

   ```powershell
   docker compose logs -f chat-server-1 chat-server-2 chat-server-3
   ```
2. Abre la misma sala en varios navegadores con usuarios distintos y envía un mensaje.
3. Busca líneas como estas:

   ```text
   instance=chat-server-1 websocket connected username="ana" room="..."
   instance=chat-server-1 redis_pubsub published room="..." eventId="..."
   instance=chat-server-2 redis_pubsub received room="..." eventId="..." source_instance="chat-server-1"
   ```

   La última línea demuestra que el mensaje publicado por `chat-server-1` llegó por Redis Pub/Sub a una conexión servida por `chat-server-2`. La distribución de conexiones depende del balanceador; abre más conexiones si por casualidad llegan a la misma instancia.

## Cómo comprobar la paginación HU-06

Al entrar a una sala, la interfaz pide:

```text
GET /api/historial/{sala}?pagina=1&limite=50
```

Si hay páginas más antiguas, aparece **Cargar mensajes anteriores**. Cada clic solicita `pagina=2`, luego `pagina=3`, etc., y añade los resultados al inicio sin sacar la conversación de la posición que se estaba leyendo.

También se puede comprobar la respuesta directamente:

```powershell
Invoke-RestMethod "http://localhost:8080/api/historial/ID_DE_SALA?pagina=1&limite=50"
Invoke-RestMethod "http://localhost:8080/api/historial/ID_DE_SALA?pagina=2&limite=50"
```

La respuesta contiene `pagina`, `limite`, `total`, `totalPaginas` y `mensajes`. El límite solicitado se restringe a un máximo de 100.

## Cómo comprobar HU-08

El worker se suscribe a `q.notificaciones`; para cada mensaje aceptado, el processor envía un `POST` JSON al destino configurado por `EXTERNAL_WEBHOOK_URL`, que en Compose apunta a `http://sistema-externo:8080/webhook`. El worker registra destino, intento, `eventId`, resultado y código HTTP, sin registrar el contenido del mensaje.

```powershell
docker compose logs -f worker-notificaciones
```

Las entradas `destination=webhook ... result=success status=2xx` confirman la entrega. El servicio externo deduplica por `eventId`; la entrega observada se puede consultar desde el propio contenedor o por el mecanismo de acceso configurado para `sistema-externo`.

## Dónde comprobar los dos niveles de balanceo

### Antes del API Gateway: HAProxy

Abre [http://localhost:8404/stats](http://localhost:8404/stats). En `api_gateways` aparecen `gateway1` y `gateway2`, su estado y los contadores de sesiones/solicitudes. La página usa el puerto publicado por Compose (`HAPROXY_STATS_PORT`, 8404 por defecto).

También puedes generar solicitudes desde PowerShell:

```powershell
1..20 | ForEach-Object { Invoke-RestMethod "http://localhost:8080/health" | Out-Null }
```

Vuelve a `/stats` y compara los contadores de ambos gateways. Este nivel distribuye tráfico entre Gateways, no entre chat-server directamente.

### Dentro del API Gateway: Consul y round-robin

El Gateway obtiene instancias saludables mediante Consul y usa round-robin para elegir la réplica del servicio. Por ejemplo, repite una consulta a un usuario existente:

```powershell
1..16 | ForEach-Object {
  (Invoke-RestMethod "http://localhost:8080/api/usuarios/NOMBRE_EXISTENTE").instance
}
```

La respuesta debe alternar entre `ms-usuarios-1` y `ms-usuarios-2` mientras ambas estén sanas. El mismo patrón de Gateway se usa para los servicios con más de una instancia, incluido `chat-server`.

## Validación de esta entrega

- HU-03: verificado con conexiones en instancias distintas; una instancia publicó y otra recibió el mismo `eventId` por Pub/Sub.
- HU-04: verificado en dos vistas abiertas: iniciar sesión sin entrar a una sala marca al usuario en verde en la sala del otro; abrir una sala en una vista nueva conserva en verde a todos los usuarios conectados; cerrar sesión quita únicamente el verde de ese usuario sin esperar al TTL. La propiedad y renovación de las claves están cubiertas por una prueba de regresión en Redis en memoria.
- HU-05: el código establece la expiración de 3 segundos; la verificación en vivo con `MONITOR` o `TTL` queda como prueba manual pendiente.
- HU-06: verificado en una sala con 55 eventos. La web cargó la segunda página de 50 y ocultó el botón al no quedar más páginas. `go test ./...` pasó en `ms-historial`.
- HU-08: el worker entregó un evento al webhook y recibió HTTP 202.
- HAProxy: `/stats` respondió HTTP 200.
- Balanceo interno: 16 solicitudes se distribuyeron en partes iguales entre las dos réplicas de `ms-usuarios` (8 por instancia).
- Comprobaciones de código: `go test ./...` pasó en `chat-server` y `ms-historial`; `node --check web-client/app.js` y `git diff --check` pasaron.

La reconexión automática del WebSocket al caer una instancia (HU-09) es un requisito distinto y no forma parte de los cambios descritos en este documento.
