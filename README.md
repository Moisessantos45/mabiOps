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
  - Salida completa del comando (`output`) para auditoría y depuración.
  - Duración (`duration_ms`) y marcas de tiempo (`started_at`, `finished_at`).
- **Seguridad integrada**:
  - Autenticación con tokens **PASETO** y soporte para **2FA (TOTP)**.
  - Secretos individuales por proyecto para validar webhooks.
  - Rate limiting con **Redis** (patrón Token Bucket atómico en Lua con fallback automático en memoria).

## Stack tecnológico

- **Lenguaje / Framework**: Go + [Gin](https://github.com/gin-gonic/gin)
- **Base de datos**: SQLite con [GORM](https://gorm.io/) (`database.db`)
- **Caché y Rate Limiting**: Redis (`go-redis/v9`)
- **Autenticación y correo**: PASETO, TOTP (`gotp`) y Resend

## Estructura del proyecto

```text
.
├── config/                  # Conexión a SQLite, inicialización, seed, Redis y correo
├── internal/
│   ├── features/
│   │   ├── auth/            # Autenticación, sesiones y 2FA
│   │   ├── projects/        # Gestión de proyectos y despliegues
│   │   └── user/            # Gestión de usuarios
│   ├── models/              # Modelos GORM (Auth, User, Project, Deployment)
│   ├── routes/              # Registro de rutas HTTP
│   └── shared/              # Middlewares (rate limit, recovery, request ID), helpers y utilidades
└── main.go                  # Punto de entrada del servidor HTTP
```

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
