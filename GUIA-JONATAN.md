# Guía de trabajo por etapas — `ms-usuarios` y `ms-salas`

Esta guía organiza el trabajo asignado a Jonatan en cambios pequeños. Cada etapa tiene una validación propia; no se avanza a la siguiente hasta revisar el resultado y confirmar que las pruebas siguen pasando.

## Conclusión antes de empezar

La funcionalidad principal ya estaba implementada y probada. Las dos migraciones de persistencia también están implementadas: `ms-salas` usa `salas_db` y `ms-usuarios` usa `usuarios_db`.

La guía combina dos indicaciones: “cada microservicio tiene su propia base de datos en RAM (una base por servicio)” y “15 contenedores propios más las bases de datos”, con PostgreSQL/MongoDB sugeridos, una base por microservicio. Para avanzar, la decisión recomendada es **un solo contenedor/servidor PostgreSQL con una base lógica independiente por microservicio**; no un contenedor PostgreSQL por cada uno. Redis se conserva para Pub/Sub y estado efímero del chat.

Hay una ambigüedad literal que debe quedar visible: PostgreSQL es persistente, no una base estrictamente en RAM. Esta propuesta sigue la tabla de tecnologías y da persistencia; si el docente exige que cada servicio tenga además su propia base en RAM, Redis tendría que cubrir ese requisito explícitamente por servicio. No presentar esa interpretación como confirmada por el docente.

Estado actual de los módulos asignados:

- `ms-usuarios` guarda usuarios en `usuarios_db` y comparte esa base entre sus dos réplicas. Al arrancar importa de forma idempotente los usuarios heredados de Redis DB 0.
- `ms-salas` guarda salas y miembros en `salas_db` de PostgreSQL. Las preferencias de notificación también persisten.

Las funciones pasan sus pruebas, pero **la exigencia de una base por microservicio no queda demostrada todavía**. La arquitectura recomendada queda definida abajo; no reportarla como completada hasta migrar y probar el almacenamiento.

## Alcance asignado

Según [GUIA-EQUIPO.md](./GUIA-EQUIPO.md), el alcance es `ms-usuarios/` y `ms-salas/`:

- Registro y consulta de usuarios.
- Crear y listar salas, consultar una sala y unirse a ella.
- Mantener y devolver la preferencia `notificationsActive`.
- Revisar el almacenamiento compartido de usuarios para que ambas réplicas sean consistentes.

Coordinar antes de cambiar rutas, JSON, Compose, Consul, gateway o contratos consumidos por `chat-server`, historial, worker o cliente web. No importar paquetes Go de un microservicio a otro.

## Estado inicial verificado

- `docker compose up --build -d` levantó el Compose local.
- `docker/smoke-test.ps1` pasó: registro idempotente, consulta compartida en `ms-usuarios-1` y `ms-usuarios-2`, creación/listado de sala, preferencia de notificaciones, unión, chat WebSocket e historial.
- `go test ./...` pasó en `ms-usuarios`, incluidas pruebas HTTP del controlador para registro, duplicados, entrada inválida y consulta.
- `go test ./...` pasó en `ms-salas`, incluidas pruebas HTTP de crear/listar/consultar, duplicar una sala, unirse sin duplicar miembros, consultar/unirse a una sala inexistente, valor predeterminado de `notificationsActive` y conservación de la preferencia al unirse. Go reportó bloqueo temporal de Windows al limpiar `controllers.test.exe` en algunos intentos; los reintentos seriales terminaron correctamente.
- El smoke test se volvió a ejecutar después de las pruebas de salas y pasó hasta historial.
- El script de smoke test cierra los WebSockets con `CloseOutputAsync`, porque pueden quedar frames pendientes al limpiar.

## Contraste con la guía del proyecto

| Requisito | Estado observado |
| --- | --- |
| `ms-usuarios`: registro y consulta; mínimo dos réplicas | Implementado en PostgreSQL (`usuarios_db`). Compose declara dos instancias y ambas usan la misma base; el smoke test verifica consultas desde ambas. |
| Usuario duplicado devuelve HTTP 409 | Implementado en el controlador y la lógica de servicio. Falta una prueba HTTP directa para proteger el código de respuesta ante regresiones. |
| `ms-salas`: crear, listar y unirse | Implementado con PostgreSQL (`salas_db`). Las pruebas y el smoke test cubren el contrato; también se verificó que una sala sobrevive al reinicio del contenedor. |
| Consultar sala y controlar `notificationsActive` | Implementado. El controlador tiene prueba de crear/leer con `true` y actualizar a `false`; el smoke test revisa el valor al crear. |
| El chat usa la membresía y la preferencia de la sala | Integrado: `chat-server` consulta la sala y copia su preferencia al evento. El smoke test cubre el camino con notificaciones activas hasta historial. |
| Base de datos por microservicio | PostgreSQL en un único contenedor con bases lógicas separadas. `ms-usuarios` usa `usuarios_db` y `ms-salas` usa `salas_db`; Redis continúa para Pub/Sub/estado efímero e idempotencia. |

**Decisión de alcance:** `ms-salas` acepta cualquier nombre de usuario no vacío al unirse y no consulta `ms-usuarios`. Se conserva así porque los requisitos describen registro y membresía como operaciones, pero no exigen que `ms-salas` verifique el registro antes de cada unión. La interfaz normal lleva al usuario por el flujo de registro. Añadir una llamada entre servicios para esta validación ampliaría el contrato y el acoplamiento sin ser necesario para los criterios actuales. Si el docente o equipo establece esa regla explícitamente, tratarla como un cambio coordinado.

## Secuencia de trabajo

### Etapa 1 — Proteger el contrato HTTP de usuarios

**Objetivo:** tener pruebas del comportamiento público antes de cambiarlo.

**Estado: completada.** Las pruebas están en `ms-usuarios/controllers/usuario_controller_test.go`; `go test ./...` pasó. No fue necesario modificar la lógica del servicio.

1. Añadir pruebas focalizadas del controlador de usuarios para:
   - registro válido (`201`);
   - nombre duplicado (`409`);
   - JSON/nombre inválido (`400`);
   - consulta de usuario existente (`200`) e inexistente (`404`).
2. No probar Redis con mocks como sustituto del smoke test: la consistencia entre réplicas ya se comprueba en integración.
3. Ejecutar desde `ms-usuarios/`:

   ```powershell
   go test ./...
   ```

**Criterio para cerrar:** pruebas nuevas y existentes pasan; no cambia el contrato usado por la web ni las rutas.

### Etapa 2 — Proteger las operaciones de salas

**Objetivo:** probar el comportamiento completo de las salas y sus miembros.

**Estado: completada.** Las pruebas HTTP están en `ms-salas/controllers/sala_controller_test.go`; `go test ./...` pasó al reintentar en serie. No fue necesario modificar la lógica de `ms-salas`.

1. Añadir pruebas de controlador/servicio para crear, listar, obtener y unirse.
2. Comprobar duplicados al crear, sala inexistente al consultar/unirse y que un miembro repetido no se agregue dos veces.
3. Ejecutar desde `ms-salas/`:

   ```powershell
   go test ./...
   ```

**Criterio para cerrar:** las respuestas y el estado de miembros son correctos sin romper rutas ni DTO existentes.

### Etapa 3 — Cerrar la preferencia de notificaciones

**Objetivo:** cubrir los casos que conectan salas con Telegram.

**Estado: completada.** Las pruebas de default `false`, actualización y conservación al unirse pasan en `ms-salas/controllers/sala_controller_test.go`. `go test ./...` pasó tras reintento serial y el smoke test integrado volvió a pasar.

1. Comprobar que omitir `notificationsActive` al crear produce `false`.
2. Comprobar que crear con `true`, consultar y actualizar en ambas direcciones conserva/devuelve el valor esperado.
3. Comprobar que una unión no borra la preferencia de la sala.
4. Ejecutar las pruebas de `ms-salas/` y después el smoke test:

   ```powershell
   go test ./...
   powershell -NoProfile -ExecutionPolicy Bypass -File ..\docker\smoke-test.ps1
   ```

   Si se ejecuta desde la raíz, usar `.\docker\smoke-test.ps1`.

**Criterio para cerrar:** una sala configurada con notificaciones activas llega al flujo integrado; el smoke test confirma el evento en historial. Telegram real requiere credenciales locales y se prueba aparte.

### Etapa 4 — Resolver la validación de usuarios al unirse

**Estado: decisión tomada; no requiere cambio de código según los criterios actuales.**

Mantener la validación actual de nombre no vacío. No añadir una dependencia HTTP/Consul entre `ms-salas` y `ms-usuarios` mientras el requisito no la pida.

### Etapa 5 — Confirmar el alcance de almacenamiento

**Estado: migraciones de usuarios y salas, y validación integrada completadas.**

Usar un contenedor PostgreSQL en Compose, con bases lógicas aisladas (`usuarios_db`, `salas_db` y una por cada otro microservicio que persista datos). Cada servicio accede solo a su propia base; las réplicas de `ms-usuarios` comparten `usuarios_db`. No desplegar un contenedor PostgreSQL por microservicio. Mantener Redis para Pub/Sub y estado efímero; no usarlo como sustituto de la persistencia PostgreSQL.

Al iniciar, `ms-usuarios` importa los registros heredados de `users:username:*` de Redis DB 0 a `usuarios_db` de forma idempotente; las nuevas operaciones usan PostgreSQL. Redis DB 1 se mantiene para idempotencia y Redis Pub/Sub para el chat. La validación integrada del Compose, la importación de datos heredados y el smoke test completaron correctamente. La frase “base en RAM por servicio” sigue siendo ambigua; la implementación prioriza la tabla de PostgreSQL/MongoDB y la persistencia solicitada.

### Etapa 6 — Validación final

**Estado: validación funcional actual completada.** Las pruebas de ambos módulos y el smoke test integrado pasan; la usuaria confirmó que la interfaz también funciona. Telegram real, la DLQ bajo fallo y el failover siguen fuera de esta validación.

Desde cada módulo, ejecutar las pruebas por separado para evitar bloqueos temporales de Windows:

```powershell
Set-Location .\ms-usuarios
go test ./...
Set-Location ..\ms-salas
go test ./...
Set-Location ..
powershell -NoProfile -ExecutionPolicy Bypass -File .\docker\smoke-test.ps1
```

Después verificar en la interfaz registro, creación de sala, unión con un segundo usuario y mensajes en vivo. No considerar como validados por el smoke test Telegram real, la DLQ ni la caída/reconexión de instancias: son pruebas separadas.

## Regla de avance

En cada etapa: acordar el caso → añadir una prueba que lo compruebe → ejecutar las pruebas del módulo → implementar solo si la prueba revela una brecha → repetir pruebas → revisar el diff. Mantener los cambios dentro de `ms-usuarios/` y `ms-salas/`, salvo coordinación explícita para un contrato transversal.
