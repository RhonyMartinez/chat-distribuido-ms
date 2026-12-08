# sd-balanceo

Taller de balanceo de carga para **Sistemas Distribuidos** (Unicauca): HAProxy → 2 API gateways → Consul → 2 instancias de `ms-cursos` y 2 de `ms-matriculas`, en Go, con 8 escenarios de prueba en k6.

```bash
docker compose up -d --build --wait
curl -i localhost:8080/api/cursos
./scripts/prueba.sh 05
```

- Consul: http://localhost:8500
- Estadísticas de HAProxy: http://localhost:8404

La arquitectura completa, la API, los escenarios y las convenciones están en [CLAUDE.md](CLAUDE.md).
