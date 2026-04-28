# Local pgvector Postgres

Migrations `00004_memory_foundation.sql` require the `vector` extension (`CREATE EXTENSION vector`, `vector(1536)`).

## Start

```bash
cd infra/pg && docker compose up -d
```

## DATABASE_URL

Use:

```bash
postgres://postgres:postgres123@localhost:5432/milo?sslmode=disable
```

## Adapting an existing Dockerized Postgres

Make sure the image/package includes pgvector. If your current image does not expose `vector`, installing it in a running container is image/OS-specific and it is usually easier to migrate data to a pgvector image.

Check availability:

```sql
SELECT * FROM pg_available_extensions WHERE name='vector';
```

Then enable it:

```sql
CREATE EXTENSION IF NOT EXISTS vector;
```

## Run migrations

```bash
cd api && go run ./cmd migrate up
```

or:

```bash
task migrate:up
```
