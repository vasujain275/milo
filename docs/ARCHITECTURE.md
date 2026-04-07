# Milo — System Architecture

**Version:** 0.1 (MVP)  
**Status:** Pre-development  
**Last Updated:** April 2026

---

## Table of Contents

1. [Philosophy](#1-philosophy)
2. [System Overview](#2-system-overview)
3. [Tech Stack](#3-tech-stack)
4. [Service Architecture](#4-service-architecture)
5. [Data Architecture](#5-data-architecture)
6. [Communication Patterns](#6-communication-patterns)
7. [Authentication & Security](#7-authentication--security)
8. [Metadata Caching Architecture](#8-metadata-caching-architecture)
9. [External Provider Integrations](#9-external-provider-integrations)
10. [Real-Time & Streaming](#10-real-time--streaming)
11. [Memory Architecture](#11-memory-architecture)
12. [Knowledge Graph Model](#12-knowledge-graph-model)
13. [Background Processing](#13-background-processing)
14. [Deployment Overview](#14-deployment-overview)

---

## 1. Philosophy

### Agent-First, Memory-Centric

Milo is not a tracking app with an AI feature bolted on. The conversational agent is the product. Every architectural decision flows from this principle:

- **Conversation is the primary interface** — all other views are supporting context
- **Memory is the differentiator** — Milo remembers across sessions, never asks users to repeat themselves
- **Explainability is non-negotiable** — every recommendation has a rationale
- **Provider data is input, not output** — external services feed Milo's understanding, but Milo owns the user relationship

### Design Principles

| Principle | Implication |
|-----------|-------------|
| Hexagonal Architecture | Domain logic is isolated from infrastructure concerns |
| Event-Driven Where Async | Long-running tasks (provider sync, embedding generation) use job queues |
| Vendor Abstraction | LLM provider, embedding model, and vector store are swappable |
| Mobile-First Resilience | Streaming, reconnect, and offline patterns are first-class concerns |
| Explicit Over Implicit | Write-backs to providers only happen with user confirmation |
| Local-First Data | User watch history is owned locally, providers are optional import/export channels |

---

## 2. System Overview

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                              Mobile Client                                   │
│                         (Flutter + Drift SQLite)                            │
│   ┌─────────────┐  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐       │
│   │    Chat     │  │   Discover  │  │   Profile   │  │  Providers  │       │
│   └──────┬──────┘  └──────┬──────┘  └──────┬──────┘  └──────┬──────┘       │
└──────────┼────────────────┼────────────────┼────────────────┼───────────────┘
           │                │                │                │
           ▼                ▼                ▼                ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                            API Gateway Layer                                 │
│                           (Go + Chi Router)                                  │
│  ┌────────────────────────────────────────────────────────────────────────┐ │
│  │   Google OAuth  │  JWT Auth  │  Rate Limiting  │  Request Logging      │ │
│  └────────────────────────────────────────────────────────────────────────┘ │
│                                    │                                         │
│                    ┌───────────────┴───────────────┐                        │
│                    ▼                               ▼                        │
│  ┌──────────────────────────┐    ┌──────────────────────────┐              │
│  │      REST Handlers       │    │      SSE Handlers        │              │
│  │  (CRUD, Auth, Providers) │    │   (Chat Streaming)       │              │
│  └──────────────────────────┘    └──────────────────────────┘              │
└─────────────────────────────────────────────────────────────────────────────┘
           │                                         │
           ▼                                         ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                          Main Backend Services                               │
│                              (Go Domain)                                     │
│  ┌────────────┐ ┌────────────┐ ┌────────────┐ ┌────────────┐ ┌────────────┐│
│  │   Users    │ │   Chat     │ │  Providers │ │  Entity    │ │ Onboarding ││
│  │  Service   │ │  Service   │ │   Service  │ │ Resolution │ │  Service   ││
│  └────────────┘ └────────────┘ └────────────┘ └────────────┘ └────────────┘│
└─────────────────────────────────────────────────────────────────────────────┘
           │                │                │
           ▼                ▼                ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                              Data Layer                                      │
│  ┌─────────────────┐  ┌─────────────────┐  ┌─────────────────┐              │
│  │   PostgreSQL    │  │      Redis      │  │  Redis Streams  │              │
│  │  (Primary Data) │  │ (Cache/Session) │  │   (Job Queue)   │              │
│  └─────────────────┘  └─────────────────┘  └─────────────────┘              │
└─────────────────────────────────────────────────────────────────────────────┘
                                    │
                    ┌───────────────┴───────────────┐
                    │         REST + Streams        │
                    ▼                               ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                             AI Service                                       │
│                      (Python + FastAPI + PocketFlow)                         │
│  ┌────────────────────────────────────────────────────────────────────────┐ │
│  │                        Agent Orchestration                              │ │
│  │  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐                  │ │
│  │  │  Chat Agent  │  │  Rec Agent   │  │ Memory Agent │                  │ │
│  │  │ (PocketFlow) │  │ (PocketFlow) │  │ (PocketFlow) │                  │ │
│  │  └──────────────┘  └──────────────┘  └──────────────┘                  │ │
│  └────────────────────────────────────────────────────────────────────────┘ │
│  ┌────────────────────────────────────────────────────────────────────────┐ │
│  │                          Infrastructure                                 │ │
│  │  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐                  │ │
│  │  │   LiteLLM    │  │     Mem0     │  │   Clients    │                  │ │
│  │  │ (LLM Proxy)  │  │   (Memory)   │  │ (Qdrant/FK)  │                  │ │
│  │  └──────────────┘  └──────────────┘  └──────────────┘                  │ │
│  └────────────────────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────────────────────┘
           │                │                │
           ▼                ▼                ▼
┌─────────────────┐  ┌─────────────────┐  ┌─────────────────┐
│     Qdrant      │  │    FalkorDB     │  │   LLM Provider  │
│  (Vector Store) │  │ (Knowledge Graph)│  │  (OpenRouter)   │
└─────────────────┘  └─────────────────┘  └─────────────────┘
```

### Service Boundaries

| Service | Responsibility | Technology |
|---------|---------------|------------|
| **Mobile Client** | UI, local cache, offline resilience | Flutter, Drift |
| **Main Backend** | Auth, REST API, SSE streaming, provider OAuth, entity resolution | Go, Chi, PostgreSQL, Redis |
| **AI Service** | Agent orchestration, LLM calls, memory, recommendations | Python, FastAPI, PocketFlow |
| **Qdrant** | Vector similarity search | Qdrant (Docker) |
| **FalkorDB** | Knowledge graph queries | FalkorDB (Docker) |

---

## 3. Tech Stack

### Main Backend (Go)

| Component | Technology | Purpose |
|-----------|------------|---------|
| Language | Go 1.23+ | Fast, type-safe, excellent concurrency |
| Router | Chi | Lightweight, idiomatic HTTP router |
| Database | PostgreSQL 16+ | Primary relational data store |
| DB Driver | pgx/v5 | High-performance PostgreSQL driver |
| Migrations | Goose | Schema versioning |
| Query Gen | SQLC | Type-safe SQL → Go code generation |
| Cache/Queue | Redis 7+ | Sessions, cache, job queues |
| Streaming | Redis Streams | Async job processing |

### AI Service (Python)

| Component | Technology | Purpose |
|-----------|------------|---------|
| Language | Python 3.12+ | ML ecosystem, async support |
| Framework | FastAPI | Async HTTP, SSE, Pydantic validation |
| Agent Framework | PocketFlow | Lightweight agent orchestration (~100 lines) |
| LLM Abstraction | LiteLLM | Unified API across providers (OpenRouter, OpenAI, Anthropic) |
| Memory Layer | Mem0 | Preference extraction, memory storage/retrieval |
| Vector Client | qdrant-client | Async vector operations |
| Graph Client | falkordb-py | Cypher queries over Bolt protocol |

### Data Stores

| Store | Technology | Purpose |
|-------|------------|---------|
| Primary DB | PostgreSQL 16+ | Users, conversations, messages, provider tokens |
| Cache/Session | Redis 7+ | JWT sessions, API cache, rate limiting |
| Job Queue | Redis Streams | Async tasks (sync, embedding, ingestion) |
| Knowledge Graph | FalkorDB | Entity relationships, recommendation traversal |
| Vector Store | Qdrant | Semantic search (titles, preferences, conversations) |

### Mobile Client

| Component | Technology | Purpose |
|-----------|------------|---------|
| Framework | Flutter 3.x | Cross-platform (Android first, iOS post-v1) |
| Local DB | Drift (SQLite) | Offline cache, message persistence |
| State | Riverpod / Bloc | Reactive state management |
| Auth | Google Sign-In | OAuth flow with native SDK |
| HTTP | Dio | REST client with interceptors |
| SSE | EventSource | Server-sent events for streaming |

### Infrastructure

| Component | Technology | Purpose |
|-----------|------------|---------|
| Containerization | Docker | Consistent deployment |
| Orchestration | Docker Compose | Multi-container development |
| Reverse Proxy | Caddy | SSL termination, routing |
| CI/CD | GitHub Actions | Automated testing and deployment |

---

## 4. Service Architecture

### 4.1 Main Backend — Hexagonal Architecture

The Go backend follows hexagonal (ports & adapters) architecture, isolating domain logic from infrastructure:

```
internal/
├── domain/           # Pure business logic, no external deps
│   ├── user/
│   ├── conversation/
│   ├── message/
│   ├── provider/
│   ├── watchhistory/
│   ├── onboarding/       # Onboarding and taste quiz
│   └── entity/
├── ports/            # Interfaces (what the domain needs)
│   ├── repositories/ # Data access interfaces
│   ├── services/     # External service interfaces
│   └── handlers/     # HTTP handler interfaces
├── adapters/         # Implementations (how it's done)
│   ├── postgres/     # PostgreSQL repositories
│   ├── redis/        # Cache, session, queue adapters
│   ├── http/         # Chi handlers
│   ├── sse/          # SSE streaming handlers
│   └── providers/    # AniList, TMDb, Trakt clients
└── app/              # Application wiring, DI
```

**Key Patterns:**
- Repository pattern for all data access
- Service interfaces for external dependencies
- Dependency injection at application startup
- Domain types have no infrastructure imports

### 4.2 AI Service — PocketFlow Agent Architecture

PocketFlow uses a **Graph + Shared Store** model for agent orchestration:

```
ai_service/
├── agents/
│   ├── chat/           # Main conversation agent
│   │   ├── nodes/      # Decision, respond, clarify nodes
│   │   └── flow.py     # Chat flow definition
│   ├── recommend/      # Recommendation agent
│   │   ├── nodes/      # Retrieve, rank, explain nodes
│   │   └── flow.py
│   └── memory/         # Memory extraction agent
│       ├── nodes/      # Extract, validate, store nodes
│       └── flow.py
├── core/
│   ├── llm.py          # LiteLLM wrapper
│   ├── memory.py       # Mem0 client
│   ├── vector.py       # Qdrant client
│   └── graph.py        # FalkorDB client
├── api/
│   ├── routes/
│   └── deps.py         # FastAPI dependencies
└── main.py
```

**PocketFlow Pattern:**

```python
# Conceptual flow structure
class DecideAction(Node):
    def prep(self, shared):
        # Read context, memory, history from shared state
        return {"context": shared["context"], "memory": shared["memory"]}
    
    def exec(self, inputs):
        # LLM decides next action
        return call_llm(inputs)
    
    def post(self, shared, prep_res, exec_res):
        # Return action label for routing
        return exec_res["action"]

# Flow connects nodes with labeled transitions
decide = DecideAction()
recommend = RecommendNode()
respond = RespondNode()

decide - "recommend" >> recommend
decide - "respond" >> respond
recommend - "done" >> respond

flow = Flow(start=decide)
```

**Shared State Pattern:**
- Conversation history injected into `shared["history"]`
- Retrieved memories injected into `shared["memory"]`
- Graph context injected into `shared["graph_context"]`
- Vector search results in `shared["similar_titles"]`

### 4.3 Onboarding Service

The onboarding module handles user taste profiling during initial setup:

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/api/v1/onboarding/status` | GET | Get user's onboarding completion status |
| `/api/v1/onboarding/nickname` | PUT | Set user's display nickname |
| `/api/v1/onboarding/quiz/questions` | GET | Get taste quiz questions (static) |
| `/api/v1/onboarding/quiz/submit` | POST | Submit quiz answers and complete onboarding |

**Quiz Question Types:**
- `single_choice` — Single selection from options (mood, pacing)
- `multi_chip` — Multiple selections with min/max limits (genres, themes)  
- `movie_grid` — Select movies from TMDB (future: proxied via backend)

**Data Flow:**
1. User signs in → Splash screen checks `onboarding_completed_at`
2. If not completed → onboarding captures content intent (`western`, `anime`, `mixed`)
3. If user chose `anime` or `mixed` → require AniList connection before anime-enabled quiz flow
4. If user chose `western` → proceed directly to western-only quiz flow
5. Quiz collects: nickname, mood preference, genres, themes, pacing, and mode-aware content selections
6. On submit: Answers saved to `taste_quiz_responses`, converted to `user_preferences`
7. `onboarding_completed_at` timestamp set → User proceeds to main app

**Onboarding Policy:**
- AniList is required only for anime-enabled onboarding paths
- Western-only users are never blocked on provider linking
- Trakt is not part of first-launch gating; it remains an optional post-onboarding import

### 4.4 Client-Server Boundary

| Operation | Protocol | Handler |
|-----------|----------|---------|
| Auth, CRUD, Provider linking | REST (JSON) | Chi handlers |
| Chat streaming | SSE | SSE handler → AI Service |
| Discover refresh | REST | Chi → AI Service |
| Background sync status | REST (polling) | Chi handlers |

---

## 5. Data Architecture

### 5.1 PostgreSQL — Primary Data

Core entities stored in PostgreSQL:

| Entity | Purpose |
|--------|---------|
| `users` | User accounts, Google OAuth subject |
| `conversations` | Chat sessions |
| `messages` | Individual messages (user + assistant) |
| `provider_connections` | OAuth tokens for AniList, Trakt |
| `watch_history` | User's watch tracking (local-first, source of truth) |
| `unified_titles` | Canonical normalized title records owned by Milo |
| `title_provider_ids` | Provider ID mapping (AniList ID ↔ TMDb ID ↔ Trakt slug) |
| `title_metadata_cache` | Bounded provider snapshots and refresh metadata |
| `user_preferences` | Extracted preferences (visible in Profile) |

#### **Watch History Schema (Local-First)**

```
watch_history:
  - id: UUID primary key
  - user_id: FK to users
  - unified_title_id: FK to unified_titles
  - status: enum (watching, completed, dropped, plan_to_watch, on_hold)
  - rating: 0-100 (nullable)
  - progress: int (episodes/chapters watched)
  - watch_date: timestamptz (when completed or last watched)
  - source: enum (manual_chat, manual_ui, import_trakt, import_anilist)
  - provider_trakt_synced_at: timestamptz (nullable, for future export)
  - provider_anilist_synced_at: timestamptz (nullable, for future export)
  - created_at, updated_at: timestamptz
```

**Design Notes:**
- Local storage is the source of truth for user watch data
- `source` tracks how the entry was created
- `provider_*_synced_at` fields are schema-ready for post-MVP bidirectional sync
- Provider import creates entries with source `import_trakt` or `import_anilist`

**Design Decisions:**
- UUID primary keys for all entities
- TIMESTAMPTZ for all timestamps
- Soft deletes where audit trail matters
- JSONB for flexible metadata fields

### 5.2 Redis — Cache, Sessions, Streams

| Use Case | Redis Structure | TTL |
|----------|-----------------|-----|
| JWT refresh tokens | `refresh_token:{hash}` → user_id | 7 days |
| API response cache | `cache:{endpoint}:{params}` → JSON | 5-60 min |
| Rate limiting | `rate:{user_id}:{endpoint}` → count | 1 min window |
| Provider sync jobs | Stream: `jobs:provider_sync` | N/A |
| Embedding jobs | Stream: `jobs:embeddings` | N/A |
| Ingestion jobs | Stream: `jobs:ingestion` | N/A |

### 5.3 FalkorDB — Knowledge Graph

**Node Types:**

| Label | Properties | Purpose |
|-------|------------|---------|
| `Title` | `unified_id`, `name`, `type`, `year`, `synopsis` | Movies, TV shows, anime |
| `Person` | `id`, `name`, `role_type` | Directors, writers, actors, voice actors |
| `Genre` | `id`, `name` | Action, Drama, Sci-Fi, etc. |
| `Theme` | `id`, `name` | Revenge, Coming-of-age, etc. |
| `Studio` | `id`, `name` | Production studios |
| `User` | `id` | User node for preference relationships |

**Relationship Types:**

| Relationship | From → To | Properties |
|--------------|-----------|------------|
| `DIRECTED` | Person → Title | — |
| `WROTE` | Person → Title | — |
| `ACTED_IN` | Person → Title | `character` |
| `VOICED` | Person → Title | `character` |
| `HAS_GENRE` | Title → Genre | — |
| `HAS_THEME` | Title → Theme | — |
| `PRODUCED_BY` | Title → Studio | — |
| `SIMILAR_TO` | Title → Title | `score` |
| `SEQUEL_OF` | Title → Title | — |
| `PREFERS` | User → Genre/Theme/Person | `confidence` |
| `WATCHED` | User → Title | `rating`, `date` |
| `DISLIKED` | User → Genre/Theme/Person | `confidence` |

**Query Patterns:**

```cypher
// Find titles by director user likes
MATCH (u:User {id: $user_id})-[:PREFERS]->(p:Person)
MATCH (p)-[:DIRECTED]->(t:Title)
WHERE NOT (u)-[:WATCHED]->(t)
RETURN t, p.name as director

// Graph snippet for recommendation
MATCH (t:Title {unified_id: $title_id})<-[:DIRECTED]-(p:Person)
MATCH (p)-[:DIRECTED]->(other:Title)<-[:WATCHED]-(u:User {id: $user_id})
WHERE other.rating >= 8
RETURN p.name, collect(other.name) as liked_works
```

### 5.4 Qdrant — Vector Store

See [VECTOR_PIPELINE.md](./VECTOR_PIPELINE.md) for detailed collection design.

**Collections:**

| Collection | Vectors | Payload | Purpose |
|------------|---------|---------|---------|
| `titles` | Title embeddings | `unified_id`, `type`, `genres`, `year` | Semantic title search |
| `preferences` | Preference embeddings | `user_id`, `confidence`, `type` | User taste matching |
| `conversations` | Conversation chunk embeddings | `user_id`, `conversation_id`, `timestamp` | Context retrieval (RAG) |

---

## 6. Communication Patterns

### 6.1 Client ↔ Main Backend

**REST API:**
- Standard JSON request/response
- JWT Bearer token in Authorization header
- Consistent error envelope: `{"error": {"code": "...", "message": "..."}}`

**SSE (Chat Streaming):**
```
GET /api/v1/chat/{conversation_id}/stream
Authorization: Bearer {access_token}

event: message_start
data: {"message_id": "..."}

event: delta
data: {"content": "Based on"}

event: delta
data: {"content": " your love of"}

event: card
data: {"type": "recommendation", "title": "...", "rationale": "..."}

event: message_end
data: {"message_id": "...", "tokens_used": 450}
```

### 6.2 Main Backend ↔ AI Service

**Synchronous (REST):**
- Chat requests: `POST /ai/chat`
- Recommendation requests: `POST /ai/recommend`
- Memory queries: `GET /ai/memory/{user_id}`
- Watch logging: `POST /ai/log-watch` (for chat-based watch detection)

**Asynchronous (Redis Streams):**

```
Stream: jobs:provider_sync
Message: {
  "job_id": "...",
  "user_id": "...",
  "provider": "anilist",
  "type": "full_sync"
}

Stream: jobs:embeddings
Message: {
  "job_id": "...",
  "type": "title",
  "unified_id": "...",
  "text": "..."
}
```

**Consumer Groups:**
- AI Service runs consumer group `ai_workers` on relevant streams
- At-least-once delivery with acknowledgment
- Dead letter handling for failed jobs

### 6.3 AI Service ↔ External Stores

| Store | Protocol | Client |
|-------|----------|--------|
| Qdrant | gRPC (6334) or REST (6333) | `qdrant-client` (async) |
| FalkorDB | Bolt (6379) | `falkordb-py` (async) |
| LLM Provider | HTTPS | LiteLLM |

---

## 7. Authentication & Security

### 7.1 Google OAuth Flow (Flutter)

```
┌─────────────┐     ┌─────────────┐     ┌─────────────┐     ┌─────────────┐
│   Flutter   │     │   Google    │     │  Go Backend │     │ PostgreSQL  │
│   Client    │     │   OAuth     │     │             │     │             │
└──────┬──────┘     └──────┬──────┘     └──────┬──────┘     └──────┬──────┘
       │                   │                   │                   │
       │ 1. Sign in tap    │                   │                   │
       │──────────────────>│                   │                   │
       │                   │                   │                   │
       │ 2. Google ID token│                   │                   │
       │<──────────────────│                   │                   │
       │                   │                   │                   │
       │ 3. POST /auth/google {id_token}       │                   │
       │───────────────────────────────────────>                   │
       │                   │                   │                   │
       │                   │   4. Verify token │                   │
       │                   │<──────────────────│                   │
       │                   │                   │                   │
       │                   │   5. Token valid  │                   │
       │                   │──────────────────>│                   │
       │                   │                   │                   │
       │                   │                   │ 6. Upsert user    │
       │                   │                   │──────────────────>│
       │                   │                   │                   │
       │ 7. {access_token, refresh_token}      │                   │
       │<──────────────────────────────────────│                   │
       │                   │                   │                   │
```

**Token Strategy:**

| Token | Lifetime | Storage | Purpose |
|-------|----------|---------|---------|
| Access Token | 15 minutes | Memory / Secure Storage | API authentication |
| Refresh Token | 7 days | Secure Storage + Redis (hashed) | Session persistence |

### 7.2 Provider OAuth (AniList, Trakt)

```
┌─────────────┐     ┌─────────────┐     ┌─────────────┐     ┌─────────────┐
│   Flutter   │     │  Go Backend │     │  Provider   │     │ PostgreSQL  │
│   Client    │     │             │     │   OAuth     │     │             │
└──────┬──────┘     └──────┬──────┘     └──────┬──────┘     └──────┬──────┘
       │                   │                   │                   │
       │ 1. GET /providers/anilist/auth-url    │                   │
       │──────────────────>│                   │                   │
       │                   │                   │                   │
       │ 2. {auth_url, state}                  │                   │
       │<──────────────────│                   │                   │
       │                   │                   │                   │
       │ 3. Open WebView   │                   │                   │
       │───────────────────────────────────────>                   │
       │                   │                   │                   │
       │ 4. Redirect with code                 │                   │
       │<──────────────────────────────────────│                   │
       │                   │                   │                   │
       │ 5. POST /providers/anilist/callback {code, state}         │
       │──────────────────>│                   │                   │
       │                   │                   │                   │
       │                   │ 6. Exchange code  │                   │
       │                   │──────────────────>│                   │
       │                   │                   │                   │
       │                   │ 7. {access, refresh}                  │
       │                   │<──────────────────│                   │
       │                   │                   │                   │
       │                   │ 8. Store encrypted tokens             │
       │                   │───────────────────────────────────────>
       │                   │                   │                   │
       │ 9. {provider_connected: true}         │                   │
       │<──────────────────│                   │                   │
       │                   │                   │                   │
       │                   │ 10. Queue: jobs:ingestion             │
       │                   │──────────────────>│                   │
```

### 7.3 Security Measures

| Measure | Implementation |
|---------|----------------|
| Password Hashing | N/A (Google OAuth only) |
| Token Storage | HTTP-only secure cookies (web) / Secure Storage (mobile) |
| CSRF Protection | SameSite cookie + state parameter |
| Provider Token Encryption | AES-256-GCM at rest in PostgreSQL |
| Rate Limiting | Redis-based sliding window |
| Input Validation | Pydantic (AI Service) + Go struct validation |

---

## 8. Metadata Caching Architecture

### 8.1 Three-Tier Cache-Aside Pattern

Milo implements a three-tier metadata caching system for title metadata from both TMDb (western content) and AniList (anime). This architecture provides fast access while minimizing provider API calls.

```
┌─────────────────────────────────────────────────────────────────┐
│                        API Request                               │
│                    GET /titles/{id}/metadata                     │
└─────────────────────────────────────────────────────────────────┘
                                │
                                ▼
┌─────────────────────────────────────────────────────────────────┐
│                     1. Check Redis                               │
│                     Key: metadata:{provider}:{id}                │
│                     TTL: 24 hours                                │
└─────────────────────────────────────────────────────────────────┘
                    │                       │
                  HIT                     MISS
                    │                       │
                    ▼                       ▼
              Return JSON      ┌──────────────────────────────────┐
                               │      2. Check PostgreSQL          │
                               │      Table: title_metadata_cache  │
                               │      TTL: Indefinite              │
                               └──────────────────────────────────┘
                                       │                │
                                     HIT              MISS
                                       │                │
                                       ▼                ▼
                              ┌────────────────┐  ┌─────────────────────┐
                              │ Warm Redis     │  │ 3. Fetch Provider   │
                              │ (async)        │  │    TMDB or AniList  │
                              │ Return JSON    │  └─────────────────────┘
                              └────────────────┘            │
                                                            ▼
                                                 ┌─────────────────────┐
                                                 │ 4. Store PostgreSQL │
                                                 │    (sync)           │
                                                 └─────────────────────┘
                                                            │
                                                            ▼
                                                 ┌─────────────────────┐
                                                 │ 5. Cache Redis      │
                                                 │    (async)          │
                                                 └─────────────────────┘
                                                            │
                                                            ▼
                                                       Return JSON
```

**Canonical ownership:**
- `unified_titles` is Milo's durable source of truth for normalized title metadata used across the app
- `title_provider_ids` maps AniList, TMDb, and Trakt identifiers onto Milo's internal title IDs
- `title_metadata_cache` stores bounded provider snapshots and refresh metadata; it is not intended to become a full provider mirror
- Redis stores hot cached responses only

**Anti-mirror policy:**
- Milo does not bulk-ingest provider catalogs into PostgreSQL
- Milo persists only titles touched by users, recommendations, imports, or bounded discover/onboarding prewarm sets
- Provider raw snapshots are bounded and refreshable, not indefinite archival storage

### 8.2 Cache Key Structure

```
# Redis keys
metadata:tmdb:movie:{tmdb_id}
metadata:tmdb:tv:{tmdb_id}
metadata:anilist:anime:{anilist_id}

# Examples
metadata:tmdb:movie:550        # Fight Club
metadata:anilist:anime:21      # ONE PUNCH MAN
```

### 8.3 Provider Routing

| Content Type | Provider | Cache Key Format |
|--------------|----------|------------------|
| Movie | TMDb | `metadata:tmdb:movie:{id}` |
| TV Show | TMDb | `metadata:tmdb:tv:{id}` |
| Anime | AniList | `metadata:anilist:anime:{id}` |

**Routing Logic:**
- All anime metadata requests → AniList
- All western content (movies, TV) → TMDb
- Provider determined by `title_type` field

### 8.4 Stale Data Handling

For ongoing/airing content, Milo tracks freshness and refreshes intelligently:

| Content Status | Refresh Strategy |
|----------------|------------------|
| Completed | Never refresh (metadata stable) |
| Airing | Refresh after next episode airs |
| Upcoming | Refresh weekly |

**Implementation:**
- `title_metadata_cache.status` field tracks content state
- `title_metadata_cache.next_airing_at` triggers background refresh
- Background refresher job scans for stale airing content

### 8.5 Graceful Degradation

| Scenario | Behavior |
|----------|----------|
| Redis down | Skip Redis, query PostgreSQL directly |
| PostgreSQL down | Serve Redis if available, else error |
| Provider API down | Serve stale data from cache |
| Provider rate limited + stale cache exists | Queue retry, serve stale data |
| Provider rate limited + no cache exists | Return temporary unavailable or partial result; do not fall back to direct client-side provider calls |

**Failure Handling:**
```go
func GetWithFallback(ctx, key) (*Metadata, error) {
    // Try Redis
    if data, err := redis.Get(ctx, key); err == nil {
        return data, nil
    }
    
    // Try PostgreSQL
    if data, err := db.GetCachedMetadata(ctx, key); err == nil {
        go warmRedis(key, data)  // Async
        return data, nil
    }
    
    // Fetch from provider
    data, err := provider.Fetch(ctx, key)
    if err != nil {
        return nil, err
    }
    
    // Persist
    db.UpsertCachedMetadata(ctx, key, data)      // Sync
    go warmRedis(key, data)                      // Async
    
    return data, nil
}
```

### 8.6 AniList Integration

**API Overview:**
- Endpoint: `https://graphql.anilist.co`
- Auth for metadata: Not required (public GraphQL API)
- Auth for user data: OAuth2 (user token required)
- Rate limit: 90 requests/minute

**Metadata vs User Data:**
- **Metadata queries** (no auth): Title details, search, seasonal anime
- **User queries** (requires token): User's anime list, ratings, watch status

**GraphQL Query Example:**
```graphql
query ($id: Int!) {
  Media(id: $id, type: ANIME) {
    id
    title {
      romaji
      english
      native
    }
    description
    coverImage { large extraLarge }
    bannerImage
    genres
    episodes
    status
    nextAiringEpisode {
      airingAt
      episode
    }
  }
}
```

### 8.7 Cache Warming Strategy

| Trigger | Action |
|---------|--------|
| User connects provider | Queue full import of their watch history metadata |
| New title added | Fetch and cache metadata immediately |
| Seasonal anime releases | Pre-warm a small ranked set of current seasonal titles |
| User search | Cache-miss triggers background cache population |

**Bounded discover prewarm:**
- Trending feeds: cache ranked IDs and minimal display fields for small sets only; refresh every 15-60 minutes
- Popular and top-rated feeds: cache small ranked sets; refresh every 6-24 hours
- Seasonal anime feeds: cache small ranked sets; refresh every 6-12 hours or near next airing windows
- Rich metadata is fetched lazily for titles the user opens, receives in recommendations, or adds to history

**Provider protection:**
- All provider access remains server-side
- Provider clients must implement request throttling, `429`/`Retry-After` handling, request coalescing, and negative caching for misses
- Milo prefers stale or partial responses over provider hammering when upstream limits are reached

## 9. External Provider Integrations

**Provider Integration Philosophy**

Provider linking is domain-specific in Milo's architecture. Western-only users can use Milo without connecting any external account. Users who choose anime-enabled onboarding paths must connect AniList because Milo treats AniList as the canonical anime metadata and history source. Trakt remains optional and is used for western history import, not first-launch gating.

**Anime Feature Gating:**
- Users first choose western-only, anime-only, or mixed mode during onboarding
- Anime-only and mixed users must connect AniList before anime-enabled quiz flow and anime recommendations unlock
- Western-only users skip AniList and see western-only content flow
- Can connect AniList later in settings to unlock anime features

When providers are connected:
- **MVP**: Milo imports watch history FROM providers (read-only)
- **Post-MVP**: Bidirectional sync will allow exporting local changes back to providers

This local-first approach reduces onboarding friction for western-only users while preserving strong anime cold-start quality through AniList-gated onboarding and optional post-onboarding sync for Trakt power users.

### 9.1 AniList (GraphQL)

| Capability | Endpoint | Rate Limit |
|------------|----------|------------|
| User profile | `query { Viewer { ... } }` | 90 req/min |
| Watch history | `query { MediaListCollection { ... } }` | 90 req/min |
| Anime metadata | `query { Media { ... } }` | 90 req/min |
| Set watch status | `mutation { SaveMediaListEntry { ... } }` | 90 req/min |

**Data Mapping:**
- `mediaId` → `anilist_id` in unified_titles
- `status` (COMPLETED, WATCHING, etc.) → internal status enum
- `score` (1-10 or 1-100) → normalized 0-100

### 9.2 TMDb (REST)

| Capability | Endpoint | Rate Limit |
|------------|----------|------------|
| Movie details | `GET /movie/{id}` | 50 req/sec |
| TV details | `GET /tv/{id}` | 50 req/sec |
| Search | `GET /search/multi` | 50 req/sec |
| Credits | `GET /movie/{id}/credits` | 50 req/sec |

**Data Mapping:**
- `id` → `tmdb_id` in unified_titles
- `title` / `name` → unified title name
- `poster_path` → CDN URL construction

**Usage Policy:**
- TMDb is Milo's canonical metadata provider for western movies and TV
- TMDb data is fetched on demand or via bounded discover prewarm sets, not bulk catalog sync
- Cached TMDb-derived data retained by Milo must stay within provider terms and should be limited to product-needed normalized fields plus bounded cache snapshots

### 9.3 Trakt (REST)

| Capability | Endpoint | Rate Limit |
|------------|----------|------------|
| Watch history | `GET /users/me/watched/movies` | 1000 req/5min |
| Ratings | `GET /users/me/ratings` | 1000 req/5min |
| Set watched | `POST /sync/history` | 1000 req/5min |

**Data Mapping:**
- `ids.tmdb` → link to TMDb metadata
- `ids.slug` → `trakt_slug` in unified_titles
- `watched_at` → watch event timestamp

**Role in Milo:**
- Trakt is a western watch-history and rating import source
- Trakt is not Milo's canonical western metadata provider
- Trakt metadata fields are used primarily for identity mapping and import enrichment

### 9.4 Entity Resolution

Milo maintains a `unified_titles` table bridging provider IDs:

| unified_id | anilist_id | tmdb_id | trakt_slug | canonical_name | type |
|------------|------------|---------|------------|----------------|------|
| ut_001 | 21 | NULL | NULL | One Punch Man | anime |
| ut_002 | NULL | 550 | fight-club-1999 | Fight Club | movie |
| ut_003 | 19 | NULL | NULL | Monster | anime |

**Resolution Rules:**
1. If `anilist_id` exists → AniList metadata wins (anime-first)
2. For western content → TMDb metadata primary, Trakt for history
3. Duplicates (e.g., Ghibli films on both) → prefer AniList, suppress duplicate

**Note:** Entity resolution works for BOTH provider-imported entries AND manually-entered titles (via TMDb/AniList metadata search).

### 9.5 Local Watch Tracking

Milo's local watch tracking is the primary source of truth for user watch data.

**Entry Methods:**

| Method | Flow | Source Value |
|--------|------|--------------|
| Chat | User says "I watched X" → Intent detection → Entity resolution → Insert | `manual_chat` |
| UI | User taps "Mark as watched" on title → Insert | `manual_ui` |
| Provider Import | Background job fetches from Trakt/AniList → Diff → Insert missing | `import_trakt` / `import_anilist` |

**Chat-Based Watch Logging:**

The Chat Agent includes a watch-logging action node in the PocketFlow graph:

```
User: "I just finished Frieren"
         ↓
DecideAction → detects watch-log intent
         ↓
LogWatchNode:
  1. Entity resolution: "Frieren" → unified_title_id
  2. Insert/update watch_history (status: completed)
  3. Update Knowledge Graph (User-WATCHED relationship)
  4. Generate confirmation response
         ↓
Milo: "Got it, I've logged Frieren as completed. How would you rate it?"
```

**Provider Import Flow (MVP):**

```
┌─────────────────┐     ┌─────────────────┐     ┌─────────────────┐
│  Provider API   │────>│   Import Job    │────>│  watch_history  │
│ (Trakt/AniList) │     │ (Redis Stream)  │     │  (PostgreSQL)   │
└─────────────────┘     └─────────────────┘     └─────────────────┘
                               │
                               ▼
                        ┌─────────────────┐
                        │ Diff & Merge    │
                        │ (last-write-wins│
                        │  on conflicts)  │
                        └─────────────────┘
```

Import jobs run:
- On initial provider link (full history import)
- Daily background sync (delta import)
- On user-triggered refresh

**Provider Export (Post-MVP):**

The schema includes `provider_*_synced_at` timestamps to track sync state. Post-MVP implementation will:
- Queue write-back jobs when local entries change
- Use last-write-wins for conflict resolution
- Update sync timestamps on successful export

---

## 10. Real-Time & Streaming

### 10.1 SSE Implementation

**Server-Side (Go):**
```
Handler:
1. Validate JWT, extract user_id
2. Create SSE response writer (flusher)
3. Forward request to AI Service
4. Stream AI response chunks to client
5. Handle client disconnect (context cancellation)
```

**Message Format:**
```
event: {event_type}
data: {json_payload}
id: {sequence_number}

```

**Event Types:**

| Event | Payload | Purpose |
|-------|---------|---------|
| `message_start` | `{message_id}` | New assistant message begun |
| `delta` | `{content}` | Text chunk |
| `card` | `{type, ...card_data}` | Embedded recommendation card |
| `graph_snippet` | `{relationship, entities}` | Inline graph context |
| `message_end` | `{message_id, tokens}` | Message complete |
| `error` | `{code, message}` | Error occurred |

### 10.2 Reconnect Handling

**Client Responsibilities:**
- Store `last_event_id` from SSE
- On disconnect, reconnect with `Last-Event-ID` header
- Buffer partial messages locally

**Server Responsibilities:**
- Maintain message buffer per conversation (Redis, 5 min TTL)
- On reconnect, replay events after `Last-Event-ID`
- If buffer expired, send `error: session_expired`

### 10.3 Mobile Resilience Patterns

| Scenario | Client Behavior | Server Behavior |
|----------|-----------------|-----------------|
| Network flap (<5s) | Auto-reconnect, resume | Replay buffered events |
| App backgrounded | Close SSE, persist state | Clean up after timeout |
| App foregrounded | Fetch conversation state, reconnect if active | Return current state |
| Extended offline | Queue user messages locally | Process on reconnect |

---

## 11. Memory Architecture

### 11.1 Mem0 Integration

Mem0 is embedded within the AI Service, configured to use:
- **Vector Store:** Qdrant (shared instance, `preferences` collection)
- **Embedder:** Abstracted via LiteLLM embedding endpoint

**Configuration Pattern:**
```python
Memory.from_config({
    "vector_store": {
        "provider": "qdrant",
        "config": {
            "host": "qdrant",
            "port": 6333,
            "collection_name": "preferences"
        }
    },
    "embedder": {
        "provider": "litellm",
        "config": {
            "model": "text-embedding-3-small"
        }
    }
})
```

### 11.2 Preference Extraction Flow

```
User message: "I really love slow-burn revenge stories like Vinland Saga"
                                    │
                                    ▼
                    ┌───────────────────────────────┐
                    │     Memory Extraction Node     │
                    │         (PocketFlow)           │
                    └───────────────────────────────┘
                                    │
                    ┌───────────────┼───────────────┐
                    ▼               ▼               ▼
            ┌─────────────┐ ┌─────────────┐ ┌─────────────┐
            │ Theme Pref  │ │ Pacing Pref │ │ Title Ref   │
            │ "revenge"   │ │ "slow-burn" │ │ "Vinland"   │
            │ conf: 0.9   │ │ conf: 0.9   │ │ positive    │
            └─────────────┘ └─────────────┘ └─────────────┘
                    │               │               │
                    ▼               ▼               ▼
                    ┌───────────────────────────────┐
                    │           Mem0.add()           │
                    │    user_id, metadata, text     │
                    └───────────────────────────────┘
                                    │
                                    ▼
                    ┌───────────────────────────────┐
                    │   Qdrant (preferences coll)   │
                    │   + FalkorDB (User-PREFERS)   │
                    └───────────────────────────────┘
```

### 11.3 Confidence Thresholding

| Confidence | Behavior |
|------------|----------|
| ≥ 0.8 (High) | Immediately actionable, used in recommendations |
| 0.5 - 0.8 (Medium) | Stored, used as supporting signal |
| < 0.5 (Low) | Stored as pending, reinforced by repetition |

**Reinforcement:**
- Same preference mentioned again → confidence += 0.2 (capped at 1.0)
- Contradicted → reduce confidence or flip preference

### 11.4 Memory Visibility

Users can view their stored preferences in Profile:

| Preference | Type | Confidence | Source |
|------------|------|------------|--------|
| "Slow-burn pacing" | Pacing | High | Conversation, Jan 15 |
| "Revenge themes" | Theme | High | Conversation, Jan 15 |
| "Dislikes isekai with OP protagonists" | Theme (negative) | Medium | Conversation, Jan 10 |

---

## 12. Knowledge Graph Model

### 12.1 FalkorDB Schema

**Node Definitions:**

```cypher
// Titles
CREATE (:Title {
  unified_id: "ut_001",
  name: "Vinland Saga",
  type: "anime",
  year: 2019,
  synopsis: "...",
  episode_count: 24,
  status: "FINISHED"
})

// People
CREATE (:Person {
  id: "p_001",
  name: "Shuhei Yabuta",
  primary_role: "director"
})

// Genres, Themes
CREATE (:Genre {id: "g_001", name: "Action"})
CREATE (:Theme {id: "th_001", name: "Revenge"})

// Users (sparse, for preference relationships)
CREATE (:User {id: "user_uuid"})
```

**Index Strategy:**

```cypher
CREATE INDEX FOR (t:Title) ON (t.unified_id)
CREATE INDEX FOR (t:Title) ON (t.name)
CREATE INDEX FOR (p:Person) ON (p.name)
CREATE INDEX FOR (u:User) ON (u.id)
```

### 12.2 Recommendation Query Patterns

**"Similar to what I watched":**
```cypher
MATCH (u:User {id: $user_id})-[w:WATCHED]->(liked:Title)
WHERE w.rating >= 8
MATCH (liked)-[:HAS_THEME]->(th:Theme)<-[:HAS_THEME]-(rec:Title)
WHERE NOT (u)-[:WATCHED]->(rec)
RETURN rec, count(th) as theme_overlap
ORDER BY theme_overlap DESC
LIMIT 10
```

**"By director I like":**
```cypher
MATCH (u:User {id: $user_id})-[:PREFERS {type: 'director'}]->(p:Person)
MATCH (p)-[:DIRECTED]->(t:Title)
WHERE NOT (u)-[:WATCHED]->(t)
RETURN t, p.name as director
```

**Graph Snippet Generation:**
```cypher
MATCH (t:Title {unified_id: $title_id})<-[:DIRECTED]-(director:Person)
OPTIONAL MATCH (director)-[:DIRECTED]->(other:Title)<-[w:WATCHED]-(u:User {id: $user_id})
WHERE w.rating >= 7
RETURN director.name, collect(DISTINCT other.name)[0..3] as your_favorites
```

Output: *"Directed by Shuhei Yabuta, who also directed [titles you rated highly]"*

---

## 13. Background Processing

### 13.1 Redis Streams Architecture

```
┌─────────────────────────────────────────────────────────────────────┐
│                         Redis Streams                                │
│  ┌─────────────────┐  ┌─────────────────┐  ┌─────────────────┐     │
│  │ jobs:ingestion  │  │ jobs:sync       │  │ jobs:embeddings │     │
│  └────────┬────────┘  └────────┬────────┘  └────────┬────────┘     │
└───────────┼────────────────────┼────────────────────┼───────────────┘
            │                    │                    │
            ▼                    ▼                    ▼
┌───────────────────────────────────────────────────────────────────┐
│                    AI Service Workers                              │
│  ┌─────────────────┐  ┌─────────────────┐  ┌─────────────────┐   │
│  │ Ingestion       │  │ Sync Worker     │  │ Embedding       │   │
│  │ Worker          │  │ (Scheduled)     │  │ Worker          │   │
│  │ - Fetch history │  │ - Nightly sync  │  │ - Generate emb  │   │
│  │ - Populate graph│  │ - Delta updates │  │ - Upsert Qdrant │   │
│  └─────────────────┘  └─────────────────┘  └─────────────────┘   │
└───────────────────────────────────────────────────────────────────┘
```

### 13.2 Job Types

| Job | Trigger | Actions |
|-----|---------|---------|
| `ingestion.full` | Provider linked (optional) | Import all history from provider, populate graph, generate embeddings |
| `ingestion.delta` | Nightly / on-demand | Fetch new history since last sync |
| `sync.writeback` | User confirms watch (Post-MVP) | Write status to provider |
| `watch.log` | User logs watch via chat/UI | Update local DB, update knowledge graph, queue embedding |
| `embedding.title` | New title indexed | Generate and store title embedding |
| `embedding.preference` | New preference extracted | Generate and store preference embedding |
| `embedding.conversation` | Conversation ends | Chunk and embed conversation |

### 13.3 Worker Pattern

```python
# Consumer group pattern
async def run_worker(stream: str, group: str, consumer: str):
    while True:
        messages = await redis.xreadgroup(
            group, consumer, {stream: ">"}, count=10, block=5000
        )
        for msg_id, data in messages:
            try:
                await process_job(data)
                await redis.xack(stream, group, msg_id)
            except Exception as e:
                # Retry or move to DLQ
                await handle_failure(stream, msg_id, e)
```

### 13.4 Hybrid Sync Strategy

| Sync Type | Trigger | Scope |
|-----------|---------|-------|
| Full Sync | Provider link | All history |
| Delta Sync | Nightly (2 AM UTC) | Since last sync timestamp |
| On-Demand | User pull-to-refresh | Since last sync timestamp |
| Write-back | User confirmation in chat | Single title status |

---

## 14. Deployment Overview

### 14.1 Docker Compose (Development)

```yaml
services:
  # Main Backend
  api:
    build: ./api
    ports: ["8080:8080"]
    depends_on: [postgres, redis]
    environment:
      DATABASE_URL: postgres://...
      REDIS_URL: redis://redis:6379
      AI_SERVICE_URL: http://ai:8000

  # AI Service
  ai:
    build: ./ai_service
    ports: ["8000:8000"]
    depends_on: [qdrant, falkordb, redis]
    environment:
      QDRANT_URL: http://qdrant:6333
      FALKORDB_URL: falkordb:6379
      REDIS_URL: redis://redis:6379
      LITELLM_API_KEY: ${LITELLM_API_KEY}

  # Data Stores
  postgres:
    image: postgres:16
    volumes: [postgres_data:/var/lib/postgresql/data]

  redis:
    image: redis:7
    volumes: [redis_data:/data]

  qdrant:
    image: qdrant/qdrant
    ports: ["6333:6333", "6334:6334"]
    volumes: [qdrant_data:/qdrant/storage]

  falkordb:
    image: falkordb/falkordb
    ports: ["6380:6379"]  # Avoid Redis port conflict
    volumes: [falkordb_data:/data]
```

### 14.2 Service Dependencies

```
                    ┌─────────────┐
                    │   Flutter   │
                    │   Client    │
                    └──────┬──────┘
                           │
                           ▼
                    ┌─────────────┐
                    │     API     │────────────────┐
                    │  (Go/Chi)   │                │
                    └──────┬──────┘                │
                           │                       │
              ┌────────────┼────────────┐          │
              ▼            ▼            ▼          │
       ┌───────────┐ ┌───────────┐ ┌───────────┐  │
       │ PostgreSQL│ │   Redis   │ │ AI Service│◄─┘
       └───────────┘ └───────────┘ └─────┬─────┘
                                         │
                           ┌─────────────┼─────────────┐
                           ▼             ▼             ▼
                    ┌───────────┐ ┌───────────┐ ┌───────────┐
                    │  Qdrant   │ │ FalkorDB  │ │    LLM    │
                    └───────────┘ └───────────┘ └───────────┘
```

### 14.3 Environment Configuration

| Service | Key Variables |
|---------|---------------|
| API | `DATABASE_URL`, `REDIS_URL`, `AI_SERVICE_URL`, `GOOGLE_CLIENT_ID`, `JWT_SECRET` |
| AI Service | `QDRANT_URL`, `FALKORDB_URL`, `REDIS_URL`, `LITELLM_API_KEY`, `OPENROUTER_API_KEY` |
| Qdrant | `QDRANT__SERVICE__API_KEY` (optional) |
| FalkorDB | `FALKORDB_PASSWORD` (optional) |

---

## Next Steps

1. **[VECTOR_PIPELINE.md](./VECTOR_PIPELINE.md)** — Detailed embedding generation and indexing
2. **SCHEMA.md** (future) — PostgreSQL schema definitions
3. **API.md** (future) — REST endpoint specifications
4. **DEPLOYMENT.md** (future) — Production deployment guide

---

*This document covers system architecture, tech stack, and design patterns. Implementation details (schemas, API specs, code) are maintained in separate documents.*
