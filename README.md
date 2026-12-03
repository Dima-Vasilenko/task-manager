# Task Manager API

A RESTful task management backend built with Go and PostgreSQL. The project provides user authentication, personal task management, session management, and reliable refresh token rotation.

The project focuses on backend development practices, including layered architecture, secure authentication, database transactions, concurrency control, and integration testing.

## Features

### Task Management
- Create, retrieve, update, and delete tasks.
- Retrieve all tasks belonging to the authenticated user.
- Enforce task ownership to prevent access to other users' data.
- Validate task fields and importance levels.

### Authentication and Security
- User registration and login.
- Password hashing using Argon2id.
- JWT-based access token authentication.
- Refresh token rotation.
- Refresh token reuse detection and session revocation.
- Logout from the current session or all user sessions.
- AES-256-GCM encryption of stored idempotency responses.

### Reliability
- Idempotent refresh token rotation.
- Protection against concurrent refresh requests.
- PostgreSQL transactions and row-level locking.
- Structured JSON logging using `slog`.
- Request ID generation and panic recovery middleware.

### Infrastructure
- PostgreSQL database.
- Versioned database migrations.
- Docker and Docker Compose.
- Separate database roles for the application and migrations.

## Tech Stack

| Technology | Purpose |
|---|---|
| Go 1.27.1 | Backend development |
| PostgreSQL 16 | Relational database |
| pgx/v5 | PostgreSQL driver |
| net/http | HTTP server and routing |
| JWT | Access token authentication |
| Argon2id | Password hashing |
| AES-256-GCM | Idempotency response encryption |
| Docker | Containerization |
| Docker Compose | Service orchestration |
| golang-migrate | Database migrations |
| slog | Structured logging |

## Architecture

The application follows a layered architecture:

```text
                HTTP Request
                     |
                     v
               Middleware
                     |
                     v
                  Handler
                     |
                     v
                  Service
                     |
                     v
                Repository
                     |
                     v
                PostgreSQL
```

### Main layers

- **Handler** — handles HTTP requests, validates input, and produces HTTP responses.
- **Service** — contains business logic and coordinates application operations.
- **Repository** — encapsulates database access.
- **Domain** — contains core application entities.
- **Auth** — handles JWT and refresh token functionality.
- **Security** — provides encryption functionality.
- **Middleware** — handles authentication, request IDs, logging, and panic recovery.
- **App** — initializes dependencies and configures application routes.

## Project Structure

```text
.
├── cmd/
│   └── api/              # Application entry point
├── internal/
│   ├── app/              # Application initialization and routing
│   ├── auth/             # JWT and refresh token management
│   ├── config/           # Environment configuration
│   ├── domain/           # Domain models
│   ├── handler/          # HTTP handlers
│   ├── http/
│   │   └── middleware/   # HTTP middleware
│   ├── port/              # Application interfaces
│   ├── repository/       # Database repositories
│   ├── security/         # Encryption
│   └── service/          # Business logic
├── migrations/           # Database migrations
├── init/                 # PostgreSQL initialization scripts
├── tests/
│   └── integration/      # Integration tests
├── Dockerfile
├── docker-compose.yaml
├── go.mod
└── go.sum
```

## Getting Started

### Prerequisites

- Docker
- Docker Compose

### 1. Clone the repository

```bash
git clone https://github.com/Dima-Vasilenko/task-manager.git
cd task-manager
```

### 2. Configure environment variables

Create your local environment file:

```bash
cp .env.example .env
```

Configure the required values in `.env`.

Example:

```dotenv
# PostgreSQL
DB_ADMIN_USER=postgres
DB_ADMIN_PASSWORD=change_me
DB_NAME=task_manager

APP_DB_PASSWORD=change_me
MIGRATOR_DB_PASSWORD=change_me

# Database connections
DATABASE_URL_DOCKER=postgres://task_manager_app:change_me@postgres:5432/task_manager?sslmode=disable
DATABASE_URL_MIGRATOR_DOCKER=postgres://task_manager_migrator:change_me@postgres:5432/task_manager?sslmode=disable

# Application
JWT_SECRET=change_me
REFRESH_TOKEN_TTL=168h
ENCRYPT_KEY=change_me
IDEMPOTENCY_KEY_TTL=24h
```

Use the same passwords in the database URLs as the corresponding database role passwords.

Generate a 32-byte encryption key for `ENCRYPT_KEY`, encoded in Base64:

```bash
openssl rand -base64 32
```

Use a sufficiently long random secret for `JWT_SECRET`.

**Important:** Never commit your actual `.env` file or production secrets to version control.

### 3. Start the application

```bash
docker compose up --build
```

Docker Compose starts the following services:

1. PostgreSQL database.
2. Database migration service.
3. API service after successful migrations.

The API becomes available at:

```text
http://localhost:8080
```

To stop the application:

```bash
docker compose down
```

To stop the application and remove the database volume:

```bash
docker compose down -v
```

**Warning:** Removing the volume deletes the persisted PostgreSQL data.

## API Reference

### Health

| Method | Endpoint | Authentication | Description |
|---|---|---|---|
| GET | `/health` | Public | Health check |

### Authentication

| Method | Endpoint | Authentication | Description |
|---|---|---|---|
| POST | `/auth/register` | Public | Register a new user |
| POST | `/auth/login` | Public | Authenticate a user |
| POST | `/auth/refresh` | Public | Rotate refresh token and obtain new tokens |
| POST | `/auth/logout` | Public | Revoke the current refresh token |
| POST | `/auth/logout-all` | Required | Revoke all user sessions |

### Tasks

| Method | Endpoint | Authentication | Description |
|---|---|---|---|
| GET | `/tasks` | Required | Retrieve all user's tasks |
| POST | `/tasks` | Required | Create a task |
| GET | `/tasks/{id}` | Required | Retrieve a task by ID |
| PATCH | `/tasks/{id}` | Required | Update a task |
| DELETE | `/tasks/{id}` | Required | Delete a task |

### Authorization

Protected endpoints require a valid access token in the `Authorization` header:

```http
Authorization: Bearer <access_token>
```

Each user can access and modify only their own tasks.

## Database

The project uses PostgreSQL with a dedicated `app` schema.

Database responsibilities are separated between two roles:

- `task_manager_migrator` — owns the application schema and executes migrations.
- `task_manager_app` — performs application-level database operations without schema modification privileges.

Database schema changes are managed using versioned SQL migrations.

Both `up` and `down` migrations are provided.

## Testing

The project includes:

- Unit tests for application components.
- Repository tests.
- HTTP handler tests.
- Authentication and security tests.
- Integration tests using PostgreSQL.
- Tests covering concurrent refresh token operations and idempotency behavior.

Run the Go test suite:

```bash
go test ./...
```

Integration tests require a configured test database through `TEST_DATABASE_URL` and the required database schema.

## License

See the [LICENSE](LICENSE) file for license information.