# Mabi Ops

**Mabi Ops** es una herramienta en Go pensada para automatizar el despliegue de múltiples proyectos en un servidor propio y llevar la trazabilidad de cada release desde un solo lugar.

## ¿Por qué existe este proyecto?

Desplegar una aplicación a mano entrando por SSH al servidor no suele tomar mucho tiempo por sí solo, pero cuando ya administras varios proyectos, repetir la misma rutina en distintas carpetas se vuelve tedioso y propenso a errores:

1. Conectarse al servidor.
2. Navegar al directorio del proyecto correspondiente.
3. Hacer `git pull` de la rama correcta.
4. Compilar o construir la aplicación.
5. Reiniciar el proceso en **PM2**.
6. Revisar manualmente si todo levantó bien.

**Mabi Ops** nace para eliminar ese proceso manual centralizando la configuración de cada proyecto, disparando los despliegues de forma automática (por ejemplo, mediante webhooks de GitHub) y guardando un historial claro de qué se desplegó, cuándo y con qué resultado.

Este proyecto está pensado como una **solución personal**. Aunque existen muchas herramientas de despliegue y CI/CD ya creadas, la idea es construir una herramienta a medida para mis propias necesidades y, en el proceso, aprender de primera mano cómo funciona un sistema de este tipo por dentro y profundizar en conceptos de **CI/CD**.

## Funcionalidades principales

- **Automatización de despliegues**: ejecuta el flujo completo configurado para cada proyecto (`git pull`, compilación/build y reinicio en **PM2** u otros comandos personalizados).
- **Gestión de múltiples proyectos**: registra cada repositorio de GitHub junto con su rama objetivo, comando de despliegue y secreto de webhook.
- **Trazabilidad de despliegues**: registra cada ejecución con:
  - Commit (`commit_hash`, `commit_message`) y quién lo empujó (`pusher`).
  - Estado del despliegue (`status`) y código de salida (`exit_code`).
  - Logs paso a paso en tabla hija (`deployment_logs`) con `line_number`, `stream` (`stdout`/`stderr`/`system`), `message` sanitizado (sin rutas del servidor ni códigos ANSI) y `created_at`.
  - Duración (`duration_ms`) y marcas de tiempo (`started_at`, `finished_at`).
- **Notificaciones en tiempo real (SSE)**: avisa al frontend mediante Server-Sent Events (`GET /api/v1/projects/events`) cada vez que un proyecto cambia de estado (`pending`, `running`, `success`, `failed`) para mostrar indicadores de carga al instante.
- **Seguridad integrada**:
  - Autenticación con tokens **PASETO** y soporte para **2FA (TOTP)** (obligatorio también para editar, activar/desactivar o eliminar proyectos).
  - Secretos individuales por proyecto para validar webhooks.
  - Rate limiting con **Redis** (patrón Token Bucket atómico en Lua con fallback automático en memoria).

## ¿Por qué Server-Sent Events (SSE)?

Para reflejar en tiempo real en el frontend cuándo un proyecto está desplegándose (mostrar un estado de carga en su tarjeta y actualizarlo al terminar), se eligió **SSE** frente a WebSockets o *polling* periódico por estas razones:

- **Flujo unidireccional (servidor → cliente)**: aquí solo el backend necesita empujar avisos de estado (`pending` → `running` → `success`/`failed`) cuando entra un webhook; WebSockets añadiría complejidad bidireccional innecesaria.
- **100% nativo sobre HTTP**: no requiere dependencias externas en Go (`http.Flusher` sobre Gin) ni librerías en el frontend (usa `EventSource` nativo del navegador).
- **Reconexión automática y menor carga**: el navegador reconecta el stream solo si se corta la red y evita peticiones repetitivas innecesarias (*polling*) cuando no hay despliegues en curso.
- **Sencillo de asegurar detrás de Nginx**: funciona sobre el mismo dominio HTTPS reutilizando la cookie `HttpOnly` (`withCredentials: true`), segmentado por usuario (`auth_id`), con heartbeat periódico (`: ping`), exclusión de `gzip` y `X-Accel-Buffering: no` para entrega instantánea.

## Stack tecnológico

- **Lenguaje / Framework**: Go + [Gin](https://github.com/gin-gonic/gin)
- **Base de datos**: SQLite con [GORM](https://gorm.io/) (`database.db`)
- **Caché y Rate Limiting**: Redis (`go-redis/v9`)
- **Autenticación y correo**: PASETO, TOTP (`gotp`) y Resend

## Estructura del proyecto

```text
.
├── cmd/                     # Utilidades CLI (generación de hashes bcrypt y secretos 2FA; ver cmd/README.md)
├── config/                  # Conexión a SQLite, inicialización, seed, Redis y correo
├── docs/                    # Documentación detallada por feature (auth.md, user.md, projects.md)
├── internal/
│   ├── features/
│   │   ├── auth/            # Autenticación, sesiones y 2FA
│   │   ├── projects/        # Gestión de proyectos, webhooks, runner de scripts, logs y SSE
│   │   └── user/            # Gestión de usuarios
│   ├── models/              # Modelos GORM (Auth, User, Project, Deployment, DeploymentLog)
│   ├── routes/              # Registro de rutas HTTP
│   └── shared/              # Middlewares (rate limit, recovery, request ID), helpers y utilidades
├── sql/                     # Scripts SQL auxiliares (alta manual de usuario)
└── main.go                  # Punto de entrada del servidor HTTP
```

## Endpoints de la API

Todos los endpoints están protegidos por un rate limiter global en Redis (`20 req/s`, burst `60`), además de los límites específicos por módulo. Las rutas protegidas requieren el encabezado `Authorization: Bearer <token>` (PASETO).

### Sistema

| Método | Ruta | Autenticación | Descripción |
| :--- | :--- | :--- | :--- |
| `GET` | `/` | Pública | Mensaje de bienvenida de la API. |
| `GET` | `/health` | Pública | Liveness rápido sin dependencias externas (`{"status": "ok"}`). |
| `GET` | `/ready` | Pública | Readiness con `PingContext` (timeout `1s`) a SQLite y Redis (`200` o `503`). |
| `GET` | `/api/test` | Pública | Endpoint de prueba que devuelve la IP detectada del cliente. |

### Autenticación (`/api/v1/auth`)

| Método | Ruta | Autenticación | Rate limit | Descripción |
| :--- | :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/auth/login` | Pública | Estricto (10/min) | Inicia sesión web (cookie `refresh_token` o `202 PENDING_2FA` con cookie `pre_auth_session`). |
| `POST` | `/api/v1/auth/login-mobile` | Pública | Estricto (10/min) | Inicia sesión móvil devolviendo tokens en JSON (o `session_id` si requiere 2FA). |
| `POST` | `/api/v1/auth/2fa/verify` | Pre-auth (`pre_auth_session`) | Estricto (10/min) | Verifica el código TOTP (`{"code": "123456"}`) y completa el login. |
| `POST` | `/api/v1/auth/refresh-token` | Cookie `refresh_token` | Global | Emite un nuevo access token a partir del refresh token. |
| `POST` | `/api/v1/auth/logout` | Pública / Token / Cookie | Global | Revoca la sesión actual y limpia las cookies. |
| `POST` | `/api/v1/auth/logout-mobile` | Pública / Token | Global | Cierra sesión para cliente móvil. |
| `POST` | `/api/v1/auth/forward-email-verification` | Pública | Estricto (10/min) | Reenvía el correo de verificación de cuenta. |
| `POST` | `/api/v1/auth/forgot-password` | Pública | Estricto (10/min) | Envía correo para restablecer contraseña. |
| `GET` | `/api/v1/auth/session` | Bearer Token | Global | Devuelve la información de la sesión autenticada. |
| `POST` | `/api/v1/auth/verify-email` | Bearer Token | Global | Verifica la existencia de un correo registrado. |
| `PATCH` | `/api/v1/auth/reset-password` | Bearer Token | Global | Establece una nueva contraseña (flujo de recuperación). |
| `PATCH` | `/api/v1/auth/change-password` | Bearer Token | Global | Cambia la contraseña validando la contraseña actual. |
| `POST` | `/api/v1/auth/2fa/enable` | Bearer Token | Estricto (10/min) | Activa 2FA TOTP y devuelve `secret` y `uri`. |
| `POST` | `/api/v1/auth/2fa/disable` | Bearer Token | Estricto (10/min) | Desactiva 2FA para el usuario autenticado. |

### Usuarios (`/api/v1/users`)

| Método | Ruta | Autenticación | Descripción |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/users/me` | Bearer Token | Obtiene el perfil del usuario autenticado. |
| `PUT` | `/api/v1/users/me` | Bearer Token | Actualiza los datos del perfil del usuario autenticado. |

### Proyectos y Webhooks (`/api/v1`)

| Método | Ruta | Autenticación | Rate limit | Descripción |
| :--- | :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/github/webhook` | Firma HMAC-SHA256 (`X-Hub-Signature-256`) | Webhook (1/s, burst 20) | Escucha eventos `push` de GitHub, resuelve el script del proyecto y encola el despliegue (`202 Accepted`). |
| `GET` | `/api/v1/projects/events` | Cookie `refresh_token`, Bearer o `?token=` | Global | Stream **SSE** (`text/event-stream`) en tiempo real con cambios de estado de despliegue (`pending`, `running`, `success`, `failed`) por usuario. |
| `GET` | `/api/v1/projects` | Bearer Token | Estricto (10/min) | Lista paginada de proyectos del usuario autenticado. |
| `GET` | `/api/v1/projects/:id` | Bearer Token | Estricto (10/min) | Obtiene el detalle de un proyecto por ID. |
| `GET` | `/api/v1/projects/:id/deployments` | Bearer Token | Global | Lista paginada del historial de despliegues de un proyecto (estado, commit, duración, `exit_code`). |
| `GET` | `/api/v1/projects/:id/deployments/:deploymentId` | Bearer Token | Global | Obtiene el detalle de un despliegue junto con sus registros ordenados en `logs`. |
| `GET` | `/api/v1/projects/:id/deployments/:deploymentId/logs` | Bearer Token | Global | Obtiene únicamente los logs línea por línea (`line_number`, `stream`, `message`, `created_at`) de un despliegue. |
| `POST` | `/api/v1/projects` | Bearer Token | Estricto (10/min) | Registra un proyecto (repo de GitHub, rama, nombre de script) y genera su secreto de webhook. |
| `PATCH` | `/api/v1/projects/:id` | Bearer Token + 2FA (`code`) | Estricto (10/min) | Actualiza repositorio, rama o nombre del script de despliegue (requiere código TOTP). |
| `PATCH` | `/api/v1/projects/:id/status` | Bearer Token + 2FA (`code`) | Estricto (10/min) | Alterna el estado activo/inactivo del proyecto (requiere código TOTP). |
| `DELETE` | `/api/v1/projects/:id` | Bearer Token + 2FA (`code` o `X-2FA-Code`) | Estricto (10/min) | Elimina un proyecto del usuario autenticado (requiere código TOTP). |

## Ejecución local

### Requisitos

- Go instalado (según `go.mod`)
- Instancia de Redis disponible

### Pasos

1. Crea un archivo `.env` en la raíz del proyecto con la configuración de entorno necesaria (orígenes CORS, Redis, claves de autenticación, etc.).
   - Por defecto Redis apunta a `localhost:6379` si no se definen `REDIS_HOST` / `REDIS_PORT`.
2. Ejecuta el servidor:

```bash
go run .
```

El servicio levanta por defecto en el puerto `:4111` (en modo `GO_ENV=prod` escucha en `127.0.0.1:4111`) y expone `/health` para verificación de estado.

## Estado del proyecto

En desarrollo activo. Actualmente cuenta con la base del servidor, los modelos de `Auth`, `User`, `Project` y `Deployment`, la capa de seguridad/rate limiting en Redis y el desarrollo en curso de los módulos de gestión y ejecución de despliegues.
