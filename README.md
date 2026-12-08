# UniChat distribuido

Chat distribuido por salas construido como aplicaciones Go independientes. La topología inicial conserva dos niveles de balanceo: HAProxy reparte entre dos API Gateways y el gateway enruta y balancea hacia las instancias de cada servicio.

## Arquitectura

```text
Clientes HTTP/WebSocket
        │
        ▼
HAProxy :8080 ── estadísticas :8404
        │
        ├── api-gateway-1 ─┐
        └── api-gateway-2 ─┴── ms-usuarios-1 / ms-usuarios-2
                              ├── ms-salas
                              ├── ms-historial
                              └── chat-server-1 / 2 / 3
                                       │
                                  Redis + RabbitMQ
                                       │
                              worker-notificaciones
                                ├── Bot API Telegram
                                └── sistema-externo
```

Cada servicio tiene su propio módulo Go. Los servicios de negocio siguen capas de controladores, servicios, repositorios, entidades y DTO; el gateway separa configuración de rutas, proxy y controladores. El archivo [`GUIA-EQUIPO.md`](./GUIA-EQUIPO.md) define los límites de propiedad del código.

## Estructura

```text
├── api-gateway/             Rutas, proxy y balanceo interno
├── chat-server/             Endpoint inicial para el servidor de chat
├── ms-usuarios/             Registro y consulta de usuarios
├── ms-salas/                Creación, listado y unión a salas
├── ms-historial/            Esqueleto del servicio de historial
├── worker-notificaciones/   Esqueleto del worker de notificaciones
├── sistema-externo/         Receptor inicial de webhooks idempotente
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

2. Validar y levantar la topología:

   ```powershell
   docker compose config
   docker compose up --build
   ```

3. Abrir:

   - API de entrada: <http://localhost:8080> (puerto configurable con `HTTP_PORT` en `.env`; por defecto `8080`)
   - Estadísticas de HAProxy: <http://localhost:8404/stats>
   - RabbitMQ Management: <http://localhost:15672> (`unichat` / `unichat`)

Detener los contenedores con `docker compose down`.

## Ejecución de un módulo fuera de Docker

Cada módulo puede ejecutarse por separado. Por ejemplo:

```powershell
Set-Location .\ms-usuarios
go test ./...
go run .
```

En ejecución local, configure `PORT` si el puerto `8080` está ocupado. Para llamar los servicios a través del gateway sin Docker, configure las variables `USERS_URLS`, `ROOMS_URLS`, `HISTORY_URLS` y `CHAT_URLS` con las direcciones accesibles.

## Pruebas iniciales

Con Compose arriba:

```powershell
Invoke-RestMethod http://localhost:8080/health
Invoke-RestMethod -Method Post -Uri http://localhost:8080/api/usuarios -ContentType 'application/json' -Body '{"username":"ana"}'
Invoke-RestMethod http://localhost:8080/api/usuarios/ana
Invoke-RestMethod -Method Post -Uri http://localhost:8080/api/salas -ContentType 'application/json' -Body '{"name":"estudio"}'
Invoke-RestMethod http://localhost:8080/api/salas
```

## Estado de implementación

La topología y las rutas iniciales permiten comenzar el desarrollo, pero no representan todavía todos los criterios del parcial. Falta implementar WebSocket y Redis Pub/Sub/TTL; colas, consumo y reintentos RabbitMQ/DLQ; historial persistente y paginado; notificaciones Telegram; y persistencia propia por servicio. El webhook externo actualmente almacena eventos en memoria.

Las credenciales de RabbitMQ del Compose son solo para desarrollo local. No guardes tokens reales en el repositorio; `.env` está ignorado por Git.
