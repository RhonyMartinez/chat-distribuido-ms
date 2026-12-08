-- Patrón "base de datos por servicio": cada microservicio tiene su propia
-- base lógica. Para ahorrar memoria comparten el mismo servidor PostgreSQL,
-- pero ninguno lee las tablas del otro.
CREATE DATABASE cursos;
CREATE DATABASE matriculas;
