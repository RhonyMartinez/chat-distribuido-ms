## Chat distribuido y microservicios Parcial Final

## Datos generales

Parcial práctico en grupos de 4 personas: cada grupo construye, despliega y sustenta UniChat, un chat distribuido por salas que vive detrás de un API Gateway con dos niveles de balanceo de carga.

| Aspecto | Detalle |
| --- | --- |
| Curso | Sistemas Distribuidos — Ingeniería de Sistemas, FIET, Unicauca |
| Modalidad | Proyecto en grupos de 3 a 4 estudiantes |
| Tecnologías | Libres para los servicios. Obligatorios: Redis, RabbitMQ, Docker Compose y Bot API de Telegram |
| Entregables | Codigo fuente y docker-compose.yml que levanta todo con un solo comando |
| Fecha de entrega y peso en la nota | 8 y 9 de diciembre |

## Descripción del sistema

UniChat es una plataforma de mensajería por salas para grupos de estudio: los usuarios se registran, se unen a salas y conversan en tiempo real, aunque cada uno esté conectado a una instancia distinta del servidor de chat.

## Entrada y balanceo de carga

- Todo el tráfico (HTTP y WebSocket) llega primero a un balanceador externo (HAProxy) que reparte entre al menos 2 instancias del API Gateway.

- El API Gateway enruta por prefijo (/api/usuarios, /api/salas, /api/historial, /ws) y balancea internamente entre las réplicas de cada microservicio y de los servidores de chat

- Resultado: un nivel de balanceo antes del gateway (alta disponibilidad del gateway) y otro dentro del gateway (réplicas de los servicios).

## Microservicios

- ms-usuarios: registro y consulta de usuarios. Mínimo 2 réplicas.

- ms-salas: crear, listar y unirse a salas.

- ms-historial: persiste el historial de los mensajes que llegan por RabbitMQ y expone su consulta paginada.

Cada microservicio tiene su propia base de datos en ram (una base por servicio).


## Chat distribuido con Redis

- Mínimo 3 instancias del servidor de chat: un usuario puede estar en chat-server-1 y otro en chat-server-3.

- Cada instancia publica los mensajes en el canal Redis chat:sala:{id} y se suscribe a los canales de las salas de sus clientes; así el mensaje llega a todos sin importar la instancia.

- Redis corre como contenedor independiente (broker externo), no embebido ni en memoria de un servicio.

## Presencia y «escribiendo» con claves TTL

| Clave | Valor | TTL | Renovación | Efecto en la interfaz |
| --- | --- | --- | --- | --- |
| presence:{usuario} | id de la instancia | 30 s  | Heartbeat del cliente cada 10 s (SET … EX 30) | Lista de usuarios en línea; al expirar, el usuario pasa a fuera de línea |
| typing:{sala}:{usu ario} | 1 | 3 s | En cada pulsación, máximo una escritura por segundo | «Ana está escribiendo…»; desaparece solo al expirar |

## RabbitMQ, worker y webhooks

- Al aceptar un mensaje, el servidor de chat publica un evento en el exchange chat.events (fanout) de RabbitMQ.

- La cola q.historial la consume ms-historial para persistir el mensaje.

- La cola q.notificaciones la consume el worker de notificaciones, que envía dos webhooks HTTP POST: al Bot API de Telegram del grupo (sendMessage) para las salas con notificación activa, y a un sistema externo (p. ej. un servicio de auditoría, Discord, Slack, Microsoft Teams, Google Sheets) en POST /webhook.

- Si un webhook falla, el worker reintenta con espera creciente; agotados los reintentos, el evento va a una cola de mensajes muertos (DLQ).

- El sistema externo descarta duplicados usando eventId.


## Diagrama de contenedores

![Diagrama del proyecto](./diagrama-de-contenedores.png)

Diagrama de contenedores (C4 nivel 2) - UniChat: chat distribuido + API Gateway con microservicios

## Toda petición pasa por dos niveles de balanceo antes de llegar a un servicio

El tráfico entra por el balanceador externo y el gateway; Redis une las instancias del chat en tiempo real y RabbitMQ desacopla el historial y los webhooks.

## Contenedores y tecnologías

El despliegue mínimo tiene 15 contenedores propios más las bases de datos; las tecnologías sugeridas se pueden cambiar si se cumple la responsabilidad.

| Contenedor | Tecnología sugerida | Responsabilidad | Réplicas mínimas |
| --- | --- | --- | --- |
| lb-externo | HAProxy | Repartir HTTP y WebSocket (con upgrade de conexión) entre los gateways | 1 |
| api-gateway | Spring Cloud Gateway, HAProxy o Go | Enrutar y balancear entre réplicas | 2 |
| registro de servicios | Eureka o Consul (opcional si el gateway usa upstreams fijos) | Descubrimiento de réplicas | 1 |
| ms-usuarios | Libre | Registro y consulta de usuarios | 2 |
| ms-salas | Libre | Salas, membresía y bandera de notificación | 1 |
| ms-historial | Libre | Persistir y consultar mensajes | 1 |
| chat-server | Node.js + Socket.IO, Spring WebSocket o Go | WebSocket, pub/sub en Redis, claves TTL, publicar en RabbitMQ | 3 |
| redis | Redis 7 | Pub/sub entre instancias, presencia y «escribiendo» | 1 |
| rabbitmq | RabbitMQ 3 con management | Exchange chat.events, colas q.historial, q.notificaciones y DLQ | 1 |
| worker- notificaciones | Libre | Consumir la cola, enviar webhooks, reintentar y desviar a DLQ | 1 |
| sistema-externo | Libre (un servicio mínimo basta) | Recibir el webhook, guardar y mostrar los eventos | 1 |
| bases de datos  | PostgreSQL o MongoDB | Una por microservicio | 1 por servicio |
| Bot de Telegram  | Externo (Bot API) | Mostrar los mensajes en el chat de Telegram del grupo | — |

Rutas que debe exponer el gateway:

| Ruta | Destino |
| --- | --- |
| POST /api/usuarios, GET /api/usuarios/{nombre} | ms-usuarios |
| /api/salas/** | ms-salas |
| /api/historial/** | ms-historial |
| /ws/** | chat-server (el nombre de usuario va en el handshake) |

Como el estado del chat vive en Redis, no se necesitan sesiones pegajosas: si una instancia cae, el cliente se reconecta a otra.

## Funcionalidades del usuario

Nueve historias de usuario; cada una se acepta solo si se cumple su criterio en la demostración en vivo.

| ID | Como usuario quiero… | Criterio de aceptación | Evidencia técnica |
| --- | --- | --- | --- |
| HU-01  | Registrarme con un nombre de usuario | Un nombre duplicado responde 409 | ms-usuarios a través del gateway |
| HU-02  | Crear una sala y unirme a una existente | La sala aparece en la lista de todos los usuarios | ms-salas |
| HU-03  | Enviar y recibir mensajes en tiempo real | Dos usuarios en instancias distintas ven los mensajes en menos de 1 s | Redis pub/sub; los logs muestran instancias distintas |
| HU-04  | Ver quién está en línea | Al cerrar la pestaña, el usuario sale de la lista en 30 s o menos | Clave presence:{usuario} con TTL de 30 s |
|  HU-05  | Ver «X está escribiendo…» | Aparece al teclear y desaparece 3 s o menos después de dejar de teclear | Clave typing:{sala}:{usua rio} con TTL de 3 s |
| HU-06  | Consultar el historial de una sala | Al entrar a la sala veo los últimos 50 mensajes, paginados | ms-historial alimentado por q.historial |
| HU-07  | Enviar notificaciones a telegram y sistema externo | Cada mensaje de esa sala llega al chat de Telegram y un sistema externo | Worker → Bot API del bot propio Usa un api de un Sistema externo |
| HU-08  | (Administrador) Ver los mensajes en el sistema externo | Cada mensaje aparece con su eventId, sin duplicados | Worker → POST /webhook |
| HU-09  | Seguir chateando si cae una instancia | Al detener un chat-server o un gateway, el cliente se reconecta sin perder la conversación | Balanceadores + estado en Redis |

## Rúbrica de evaluación

Once criterios suman 100 %; cada uno se califica de 0,0 a 5,0 y la nota final es la suma ponderada.

| # | Criterio | Peso | Descripción |
| --- | --- | --- | --- |
| 1 | Chat con múltiples instancias y Redis pub/sub | 15 %  | 3 o más instancias; mensajes entre usuarios de instancias distintas en tiempo real; se demuestra con logs |
| 2 | Redis como broker externo  |  5 % | Contenedor independiente, configurado por variables de entorno, canales con nombres claros |
| 3 | Clave TTL de presencia |  10 %  | TTL con heartbeat; la lista de en línea se actualiza sola al expirar |
| 4 | Clave TTL de «escribiendo»  | 5 %  | TTL corto, escrituras limitadas, indicador aparece y desaparece solo |
| 5 | RabbitMQ y worker | 10 %  | Exchange y colas durables, ack manual; si el worker cae, los mensajes se acumulan y se procesan al volver |
| 6 | Webhooks a Telegram y al sistema externo | 10 %  | Bot propio y sistema externo reciben cada mensaje; reintentos, DLQ e idempotencia por eventId |
| 7 | API Gateway y microservicios | 10 %  | 3 microservicios con base propia; todas las rutas de la tabla funcionando a través del gateway |
| 8 | Balanceo antes del gateway, comprobado en la página de estadísticas de HAProxy | 7 %  | Abrir la página de estadísticas de HAProxy (p. ej. http://localhost:8404/stats), lanzar peticiones y mostrar que las sesiones se reparten entre los 2 gateways Detener un gateway, verlo caído en la página y seguir operando |
| 9 | Balanceo dentro del API Gateway, comprobado con peticiones repetidas | 8 %  | Repetir peticiones a un endpoint de ms-usuarios que devuelva el nombre de la réplica y mostrar que responden réplicas distintas; detener una réplica y seguir sin errores |
| 10 | Despliegue | 5 % | docker compose up levanta todo desde cero; |
| 11 | Registrar con un nombre de usuario Crear una sala Unir usuario a a una sala existente Enviar y recibir mensajes en tiempo real Consultar el historial de una sala Ver el historial de mensajes | 10% |   |
| 12 | Sustentación individual | 5 %  | Explica con precisión su parte y responde preguntas sobre todo el sistema |
