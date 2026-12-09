# Verificación de HU-03 a HU-08 y balanceo

## Resumen

| Requisito | Estado | Dónde está implementado |
|---|---|---|
| HU-03: mensajes entre instancias con Redis Pub/Sub | Implementado y probado: los logs mostraron una instancia publicadora y otra receptora para el mismo `eventId`. | [redis_hub.go](./chat-server/services/redis_hub.go), [chat_service.go](./chat-server/services/chat_service.go), [chat_controller.go](./chat-server/controllers/chat_controller.go) |
| HU-04: presencia con TTL de 30 s | Implementado. Redis guarda el ID de instancia en `presence:{usuario}` y el heartbeat renueva el TTL. Conexiones activas combinan los miembros observados, revisan presencia cada segundo y publican cambios al vencer una clave. | [redis_hub.go](./chat-server/services/redis_hub.go), [chat_controller.go](./chat-server/controllers/chat_controller.go), [app.js](./web-client/app.js) |
| HU-05: indicador escribiendo con TTL de 3 s | Implementado. La clave se renueva al escribir; el cliente oculta el indicador si no recibe otra actualización. | [redis_hub.go](./chat-server/services/redis_hub.go), [chat_controller.go](./chat-server/controllers/chat_controller.go), [app.js](./web-client/app.js) |
| HU-06: historial paginado de 50 | Implementado en API y cliente. La interfaz carga 50 eventos recientes y ofrece páginas anteriores. | [historial_controller.go](./ms-historial/controllers/historial_controller.go), [postgres_message_repository.go](./ms-historial/repositories/postgres_message_repository.go), [app.js](./web-client/app.js), [index.html](./web-client/index.html) |
| HU-08: worker envía `POST /webhook` | Implementado. El worker consume `q.notificaciones` y envía el evento al URL interno del sistema externo. | [rabbitmq_consumer.go](./worker-notificaciones/services/rabbitmq_consumer.go), [webhook_processor.go](./worker-notificaciones/services/webhook_processor.go), [docker-compose.yml](./docker-compose.yml) |
| Balanceo externo HAProxy | Configurado entre dos API Gateways; estadísticas expuestas en `/stats`. | [haproxy.cfg](./docker/haproxy.cfg), [docker-compose.yml](./docker-compose.yml) |
| Balanceo interno del API Gateway | Configurado con descubrimiento Consul y round-robin por servicio. | [balanceador.go](./api-gateway/consul/balanceador.go), [service_proxy_controller.go](./api-gateway/controllers/service_proxy_controller.go) |

## Cómo se conectan los usuarios a los chat-server

El cliente abre un WebSocket en `/ws`. HAProxy deriva esa ruta a un API Gateway; ese Gateway pide a su balanceador de Consul una instancia sana de `chat-server`. La conexión WebSocket permanece atendida por la instancia elegida mientras siga abierta; no se asigna al usuario a un servidor de forma permanente.

Al conectar, cada `chat-server` guarda el nombre de usuario como clave Redis `presence:{usuario}` y el valor es su `INSTANCE_ID`, por ejemplo `chat-server-2`. La clave caduca a los 30 segundos y el heartbeat del WebSocket la renueva cada 10 segundos. Para observarla:

```powershell
docker compose exec redis redis-cli GET "presence:ana"
docker compose exec redis redis-cli TTL "presence:ana"
```

Reemplaza `ana` por el usuario conectado. Si la clave ya expiró, `GET` devuelve vacío y `TTL` devuelve `-2`.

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
| `presence:{usuario}` | ID de instancia, por ejemplo `chat-server-2` | 30 s | Heartbeat cada 10 s. Si vence, las conexiones que siguen activas detectan el cambio y publican la lista de presencia actualizada. Redis mantiene el conjunto temporal `presence:room-members:{sala}` para evitar que una lista de miembros antigua revierta el estado. |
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
- HU-04: verificado al detener `chat-server-2` durante 34 segundos. La clave de presencia venció (`TTL -2`) y el estado reflejó solo al usuario que seguía conectado.
- HU-05: el código establece la expiración de 3 segundos; la verificación en vivo con `MONITOR` o `TTL` queda como prueba manual pendiente.
- HU-06: verificado en una sala con 55 eventos. La web cargó la segunda página de 50 y ocultó el botón al no quedar más páginas. `go test ./...` pasó en `ms-historial`.
- HU-08: el worker entregó un evento al webhook y recibió HTTP 202.
- HAProxy: `/stats` respondió HTTP 200.
- Balanceo interno: 16 solicitudes se distribuyeron en partes iguales entre las dos réplicas de `ms-usuarios` (8 por instancia).
- Comprobaciones de código: `go test ./...` pasó en `chat-server` y `ms-historial`; `node --check web-client/app.js` y `git diff --check` pasaron.

La reconexión automática del WebSocket al caer una instancia (HU-09) es un requisito distinto y no forma parte de los cambios descritos en este documento.
