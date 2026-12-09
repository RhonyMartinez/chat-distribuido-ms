# Revisión de cumplimiento — UniChat

Fecha de revisión: 8 de diciembre de 2026  
Base de la revisión: rúbrica de [Chat distribuido y microservicios.md](./Chat%20distribuido%20y%20microservicios.md), diagrama de contenedores, código, pruebas automatizadas y comprobaciones disponibles en el Compose local.

## Conclusión ejecutiva

La mayor parte de la arquitectura y de las funciones está implementada. No conviene afirmar todavía que todo está aprobado: hay criterios que requieren una demostración controlada y una brecha concreta respecto a los requisitos escritos:

1. **HU-09 — reconexión automática:** el cliente marca el WebSocket como desconectado, pero no intenta reconectarlo. El README y la guía de equipo indican que hay que volver a seleccionar la sala.

Además, el documento dice que hay **11 criterios**, pero la tabla enumera **12**. Los pesos de las 12 filas sí suman 100 %. Se recomienda confirmar con el docente cuál es la numeración oficial. La rúbrica también dice “base de datos en RAM por servicio”, mientras que su tabla de tecnologías permite PostgreSQL/MongoDB: el proyecto usa PostgreSQL persistente, con una base lógica independiente por servicio.

## Estado por criterio de evaluación

| # | Peso | Estado | Implementación y ubicación | Qué falta demostrar o aclarar |
|---|---:|---|---|---|
| 1. Chat con múltiples instancias y Redis Pub/Sub | 15 % | **Implementado; evidencia parcial** | Compose define tres `chat-server`; `RedisHub` publica y se suscribe a `chat:sala:{id}`; los logs identifican instancia origen y receptora. Ver [docker-compose.yml](./docker-compose.yml#L169), [redis_hub.go](./chat-server/services/redis_hub.go#L25), [chat_controller.go](./chat-server/controllers/chat_controller.go#L75) y [chat_service.go](./chat-server/services/chat_service.go#L148). | Aún hay que abrir conexiones atendidas por instancias distintas y mostrar la entrega por Pub/Sub; medir el límite de 1 s durante la demostración. |
| 2. Redis como broker externo | 5 % | **Cumple** | Redis es un servicio/contenedor independiente; `REDIS_URL` se configura por entorno. El canal de sala tiene nombre explícito `chat:sala:<id>`. Ver [docker-compose.yml](./docker-compose.yml#L277) y [redis_hub.go](./chat-server/services/redis_hub.go#L82). | En la sustentación, mostrar Redis como contenedor separado y una publicación entre dos conexiones. |
| 3. TTL de presencia | 10 % | **Implementado; falta prueba de caída** | La clave `presence:<usuario>` guarda el ID del chat-server y vence en 30 s; los heartbeats la renuevan cada 10 s. Las conexiones activas reconcilian el estado de sala cada segundo; un script Lua publica solo cuando cambia la lista, incluso tras una expiración abrupta. Ver [redis_hub.go](./chat-server/services/redis_hub.go#L12), [chat_controller.go](./chat-server/controllers/chat_controller.go#L124) y [app.js](./web-client/app.js#L270). | Probar que, al detener el chat-server de un usuario, la lista de presencia se actualice cuando expire la clave. |
| 4. TTL de “escribiendo…” | 5 % | **Implementado; falta demo en vivo** | Redis conserva `typing:<sala>:<usuario>` por 3 s; el servidor limita publicaciones a una por segundo y la interfaz borra el indicador después de 1,8 s sin eventos. Ver [redis_hub.go](./chat-server/services/redis_hub.go#L71), [chat_controller.go](./chat-server/controllers/chat_controller.go#L174) y [app.js](./web-client/app.js#L283). | Mostrar que aparece al teclear y desaparece al dejar de hacerlo. |
| 5. RabbitMQ y worker | 10 % | **Implementado; falta prueba de caída/recuperación** | `chat.events` es fanout durable; los mensajes se publican persistentes con confirmación. `q.historial` y `q.notificaciones` son durables; el worker consume con ACK manual y configura DLQ. Ver [rabbitmq_publisher.go](./chat-server/services/rabbitmq_publisher.go#L135), [rabbitmq_consumer.go](./worker-notificaciones/services/rabbitmq_consumer.go#L62) y [rabbitmq_consumer.go](./ms-historial/services/rabbitmq_consumer.go#L65). | Falta detener el worker, comprobar que el mensaje queda en `q.notificaciones` y reiniciarlo para que procese la cola. Tampoco se ha demostrado en esta revisión una entrega real a `q.notificaciones.dlq` tras agotar reintentos. |
| 6. Webhooks a Telegram y al sistema externo | 10 % | **Implementado; repetir evidencia durante la sustentación** | Telegram se configura por variables locales; solo se activa cuando `notificar=true`. El worker reintenta, y el receptor `/webhook` deduplica por `eventId`; Discord es un destino opcional del receptor externo. Ver [telegram_notifier.go](./worker-notificaciones/services/telegram_notifier.go#L77), [webhook_processor.go](./worker-notificaciones/services/webhook_processor.go#L144), [webhook_controller.go](./sistema-externo/controllers/webhook_controller.go#L48) y [webhook_service.go](./sistema-externo/services/webhook_service.go#L23). | Ya confirmaste anteriormente que llegó una notificación a Telegram. Para la demo, usar una sala de prueba con notificaciones activas y mostrar el mismo mensaje en Telegram y en `GET /webhook/events`. No mostrar el token. La deduplicación del sistema externo está en memoria: se pierde si se reinicia ese contenedor. |
| 7. API Gateway y microservicios | 10 % | **Cumple en código y rutas** | Gateway enruta usuarios, salas, historial y WebSocket; Consul entrega instancias saludables y el balanceador interno usa round-robin. Hay tres bases PostgreSQL lógicas: `usuarios_db`, `salas_db` e `historial_db`. Ver [rutas.go](./api-gateway/config/rutas.go#L10), [balanceador.go](./api-gateway/consul/balanceador.go#L58), [docker-compose.yml](./docker-compose.yml#L87) y [init.sql](./docker/postgres/init.sql). | La base de datos es un único servidor PostgreSQL con bases lógicas separadas, no un contenedor/servidor distinto por microservicio. Confirmar con el docente si “en RAM” es literal; no coincide con PostgreSQL persistente. |
| 8. Balanceo antes del Gateway y estadísticas HAProxy | 7 % | **Configurado; falta demostrar caída de un Gateway** | HAProxy reparte entre dos gateways y expone estadísticas en `/stats`. En la revisión, `http://localhost:8404/stats` respondió HTTP 200 y mostró el backend `api_gateways`. Ver [haproxy.cfg](./docker/haproxy.cfg#L15) y [docker-compose.yml](./docker-compose.yml#L8). | En la demo, mostrar que suben los contadores de ambos gateways; detener uno, mostrarlo como caído y comprobar que las nuevas peticiones siguen respondiendo. |
| 9. Balanceo dentro del API Gateway | 8 % | **Implementado y comprobado; falta caída de réplica** | `GET /api/usuarios/{nombre}` devuelve el identificador de la réplica. En esta revisión, 16 peticiones respondieron desde `ms-usuarios-1` y `ms-usuarios-2`. Ver [usuario_controller.go](./ms-usuarios/controllers/usuario_controller.go#L58) y [service_proxy_controller.go](./api-gateway/controllers/service_proxy_controller.go#L20). | Falta detener una réplica de usuarios y repetir solicitudes para demostrar que la otra sigue respondiendo sin errores. |
| 10. Despliegue con Docker Compose | 5 % | **Compose probado; falta prueba limpia desde cero** | El Compose define los servicios, dependencias y healthchecks; el stack actual se levantó y el smoke test pasó. Ver [docker-compose.yml](./docker-compose.yml). | Para acreditar “desde cero”, ejecutar una instancia aislada con proyecto y puertos propios; no borrar los volúmenes del entorno habitual. En esta máquina el puerto local 15672 no se pudo enlazar, así que hay que asignar otro a RabbitMQ. |
| 11. Registro, salas, chat e historial web | 10 % | **Cumple; smoke test e interfaz comprobados** | El cliente implementa registro, creación/listado/unión, chat e historial paginado. El smoke test valida registro, dos réplicas de usuario, sala, WebSockets, idempotencia e historial; también comprueba entradas/salidas. Ver [app.js](./web-client/app.js#L1), [historial_controller.go](./ms-historial/controllers/historial_controller.go#L22) y [smoke-test.ps1](./docker/smoke-test.ps1#L95). | Para la presentación, recorrer el flujo completo desde el navegador con dos usuarios. |
| 12. Sustentación individual | 5 % | **No verificable desde el repositorio** | Depende de la explicación y respuestas de cada integrante. | Preparar una explicación de la parte asignada y del recorrido de una petición por HAProxy, Gateway, servicios, Redis/RabbitMQ y PostgreSQL. |

## HU-09 y otros matices importantes

- **HU-09 no debe confundirse con el criterio #9 de la rúbrica.** El criterio #9 evalúa balanceo interno de servicios; HU-09 pide reconexión automática del cliente. El cliente actual escucha el cierre del WebSocket y muestra “Desconectado”, pero no vuelve a conectarse automáticamente. Ver [app.js](./web-client/app.js#L290) y la nota de estado en [README.md](./README.md#L174). **HU-09 no cumple completamente hasta implementar y probar esa reconexión.**
- **La presencia en cierre normal y la presencia tras caída son casos distintos.** El primer caso se actualiza al instante; el segundo solo elimina la clave al vencer el TTL y no notifica a los clientes conectados.
- **El receptor externo es volátil.** Guarda eventos y deduplicación en memoria; un reinicio de `sistema-externo` borra ambos.
- **El diagrama etiqueta el cliente como Angular**, pero la implementación es HTML/CSS/JavaScript estático servido por Nginx. La funcionalidad del cliente existe; actualicen el diagrama o aclaren que la tecnología del cliente cambió.
- HAProxy sirve directamente los archivos web y envía `/api`, `/ws`, `/health` y `/gateway` a los API Gateways. Si “todo el tráfico pasa por el Gateway” se interpreta como también los archivos estáticos, esa frase de la guía debe precisarse.
- El Compose declara **17 servicios/contenedores** contando `web-client` y el contenedor PostgreSQL. La rúbrica dice “15 contenedores propios más las bases”; su tabla no enumera explícitamente `web-client`, así que aclaren el criterio de conteo en la sustentación.

## Historias de usuario declaradas

| HU | Estado | Ubicación/evidencia | Observación |
|---|---|---|---|
| HU-01 Registro de usuario; duplicado responde 409 | **Implementado y con prueba** | [usuario_controller.go](./ms-usuarios/controllers/usuario_controller.go#L35), [usuario_controller_test.go](./ms-usuarios/controllers/usuario_controller_test.go#L32) | Mostrar el registro y repetir el nombre con una clave de idempotencia nueva; debe responder 409. |
| HU-02 Crear sala y unirse a una existente | **Implementado y en smoke test** | [sala_controller.go](./ms-salas/controllers/sala_controller.go#L22), [smoke-test.ps1](./docker/smoke-test.ps1#L127) | El smoke test crea/lista sala y agrega dos miembros; en la sustentación mostrarla desde el cliente. |
| HU-03 Mensajes en tiempo real entre servidores de chat | **Implementado; falta prueba que pruebe instancias distintas y <1 s** | [chat_service.go](./chat-server/services/chat_service.go#L148), [redis_hub.go](./chat-server/services/redis_hub.go#L25), [chat_service_test.go](./chat-server/services/chat_service_test.go#L86) | El smoke test cubre dos conexiones, pero no identifica el `chat-server` atendiendo cada WebSocket ni mide latencia. |
| HU-04 Ver quién está en línea | **Implementado; falta prueba de caída** | [redis_hub.go](./chat-server/services/redis_hub.go#L36), [chat_controller.go](./chat-server/controllers/chat_controller.go#L256), [app.js](./web-client/app.js#L307) | Las conexiones activas detectan el cambio tras vencer el TTL y publican la lista actualizada; validar en una prueba de caída. |
| HU-05 Indicador “está escribiendo…” | **Implementado; falta demo en vivo** | [chat_controller.go](./chat-server/controllers/chat_controller.go#L174), [redis_hub.go](./chat-server/services/redis_hub.go#L71), [app.js](./web-client/app.js#L283) | La interfaz oculta el indicador después de 1,8 s sin eventos. |
| HU-06 Historial paginado; últimos 50 mensajes | **Implementado; probar navegación en la web** | [historial_controller.go](./ms-historial/controllers/historial_controller.go#L22), [postgres_message_repository.go](./ms-historial/repositories/postgres_message_repository.go#L74), [historial_controller_test.go](./ms-historial/controllers/historial_controller_test.go#L47), [app.js](./web-client/app.js#L306) | La API y el cliente usan páginas de 50; el botón “Cargar mensajes anteriores” agrega la página más antigua sin mover la posición visible. |
| HU-07 Notificación a Telegram y al sistema externo | **Implementado; prueba real de Telegram ya confirmada por el usuario** | [webhook_processor.go](./worker-notificaciones/services/webhook_processor.go#L144), [telegram_notifier.go](./worker-notificaciones/services/telegram_notifier.go#L77), [webhook_controller.go](./sistema-externo/controllers/webhook_controller.go#L49) | Repetir con una sala de prueba con `notificationsActive=true`; proteger los secretos. |
| HU-08 Ver eventos externos sin duplicados por `eventId` | **Implementado durante la vida del contenedor** | [webhook_service.go](./sistema-externo/services/webhook_service.go#L23), [evento_repository.go](./sistema-externo/repositories/evento_repository.go#L14), [webhook_controller.go](./sistema-externo/controllers/webhook_controller.go#L76) | La vista y la deduplicación son en memoria; sobreviven duplicados de entrega mientras el proceso siga activo, no un reinicio. |
| HU-09 Continuar si cae un chat-server o Gateway, con reconexión automática | **No cumple completamente** | [app.js](./web-client/app.js#L290), [README.md](./README.md#L174) | El cliente detecta el cierre y muestra “Desconectado”; el usuario debe volver a seleccionar la sala. Hace falta implementar y probar reconexión automática. |

## Pruebas que te recomiendo hacer

### A. Balanceo externo y recuperación de un Gateway

1. Abre <http://localhost:8404/stats> y deja visible el backend `api_gateways`.
2. En otra consola ejecuta varias consultas: `Invoke-RestMethod http://localhost:8080/health`.
3. Comprueba que aumenten las sesiones/contadores de `gateway1` y `gateway2`.
4. En una segunda consola, detén solo un Gateway: `docker compose stop api-gateway-1`.
5. Repite las consultas y muestra que siguen respondiendo por el otro; observa el Gateway caído en estadísticas.
6. Restáuralo con `docker compose start api-gateway-1`.

### B. Balanceo interno y recuperación de una réplica

1. Repite varias veces `Invoke-RestMethod http://localhost:8080/api/usuarios/<usuario-existente>` y muestra que el campo `instance` alterna entre `ms-usuarios-1` y `ms-usuarios-2`. En esta revisión ambas réplicas ya respondieron.
2. Detén solo `ms-usuarios-1`, repite las solicitudes y demuestra que `ms-usuarios-2` sigue respondiendo.
3. Restáuralo con `docker compose start ms-usuarios-1`.

### C. Presencia y escritura

1. Abre la misma sala en dos navegadores/ventanas con usuarios distintos.
2. Comprueba el indicador “está escribiendo…” y que desaparezca al dejar de teclear.
3. Cierra normalmente una ventana y verifica que el otro cliente actualice la presencia.
4. Detén abruptamente el chat-server que atiende a un usuario; al expirar la clave en 30 s, verifica que los otros clientes reciban la lista actualizada.

### D. Cola durable y recuperación del worker

En un entorno de prueba, usa una sala con notificaciones apagadas para evitar enviar mensajes de prueba a Telegram:

1. Ejecuta `docker compose stop worker-notificaciones`.
2. Envía un mensaje desde el cliente.
3. Consulta la cola dentro del contenedor con `docker compose exec rabbitmq rabbitmqctl list_queues name messages_ready messages_unacknowledged`; muestra que `q.notificaciones` conserva el mensaje.
4. Ejecuta `docker compose start worker-notificaciones` y comprueba que la cola se procesa y el evento llega al sistema externo.

La prueba de DLQ requiere forzar una respuesta fallida del sistema externo durante todos los reintentos y comprobar `q.notificaciones.dlq`. Hazla solo en un entorno de prueba, no cambiando ni compartiendo secretos.

### E. Telegram y sistema externo

Envía un mensaje a una sala de prueba con `notificationsActive=true`. Muestra el mensaje en Telegram, consulta `GET /webhook/events` en el sistema externo y confirma que el `eventId` aparece una sola vez. No compartas `.env`, token de Telegram ni URL de Discord.

### F. Arranque desde cero sin tocar el entorno habitual

Si puedes probar un Compose aislado, usa puertos distintos y no ejecutes `down -v` sobre el proyecto `unichat` habitual:

```powershell
$env:HTTP_PORT = "18081"
$env:HAPROXY_STATS_PORT = "18404"
$env:CONSUL_PORT = "18500"
$env:POSTGRES_PORT = "5434"
$env:RABBITMQ_MANAGEMENT_PORT = "18672"
docker compose -p unichat-rubrica up --build -d
powershell -NoProfile -ExecutionPolicy Bypass -File .\docker\smoke-test.ps1 -BaseUrl http://localhost:18081
```

Al terminar, solo si creaste ese proyecto aislado, puedes limpiarlo con `docker compose -p unichat-rubrica down -v`.

## Validaciones realizadas para este informe

- `go test ./...` pasó para los siete módulos: `api-gateway`, `chat-server`, `ms-usuarios`, `ms-salas`, `ms-historial`, `worker-notificaciones` y `sistema-externo`. En algunos primeros intentos Windows bloqueó temporalmente la limpieza de un ejecutable de prueba; al repetir los módulos afectados, terminaron con código 0.
- El smoke test del Compose pasó: dos usuarios, dos conexiones WebSocket, un mensaje deduplicado y dos entradas/dos salidas persistidas.
- Se probó el balanceo interno con 16 consultas y respondieron las dos réplicas de `ms-usuarios`.
- La página de estadísticas HAProxy respondió HTTP 200 y expuso el backend `api_gateways`.
- Se verificó en la interfaz que aparecen eventos de entrada y salida en el historial y en tiempo real.

Estas pruebas no sustituyen las demostraciones indicadas para caída de gateways/worker, DLQ, Telegram en vivo durante la entrega ni reconexión automática.
