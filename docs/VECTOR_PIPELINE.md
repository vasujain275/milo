# Milo — Vector Pipeline

**Version:** 0.1 (MVP)  
**Status:** Pre-development  
**Last Updated:** April 2026

---

## Table of Contents

1. [Overview](#1-overview)
2. [Embedding Strategy](#2-embedding-strategy)
3. [Title Embeddings](#3-title-embeddings)
4. [Preference Embeddings](#4-preference-embeddings)
5. [Conversation Embeddings](#5-conversation-embeddings)
6. [Qdrant Collection Design](#6-qdrant-collection-design)
7. [Semantic Search Patterns](#7-semantic-search-patterns)
8. [Indexing Pipeline](#8-indexing-pipeline)
9. [Operational Considerations](#9-operational-considerations)

---

## 1. Overview

### Purpose of Vector Search in Milo

Vector embeddings enable semantic understanding beyond keyword matching:

| Use Case | Why Vectors? |
|----------|--------------|
| "Something like Cowboy Bebop but darker" | Semantic similarity captures mood/tone, not just genre |
| Match user preferences to titles | "slow-burn revenge" preference → titles with similar themes |
| Conversation context retrieval | Find relevant past conversations for memory injection |
| Discover similar creators/styles | Director/studio style similarity beyond explicit metadata |

### Three Embedding Types

```
┌─────────────────────────────────────────────────────────────────────┐
│                        Qdrant Collections                           │
│                                                                     │
│  ┌─────────────────┐  ┌─────────────────┐  ┌─────────────────┐     │
│  │     titles      │  │   preferences   │  │  conversations  │     │
│  │                 │  │                 │  │                 │     │
│  │ Anime, Movies,  │  │ User taste      │  │ Past dialogue   │     │
│  │ TV show vectors │  │ signals         │  │ for RAG         │     │
│  │                 │  │                 │  │                 │     │
│  │ ~50K vectors    │  │ ~10 per user    │  │ ~100 per user   │     │
│  │ (MVP estimate)  │  │                 │  │                 │     │
│  └─────────────────┘  └─────────────────┘  └─────────────────┘     │
└─────────────────────────────────────────────────────────────────────┘
```

---

## 2. Embedding Strategy

### Model Selection — Abstracted via LiteLLM

Milo uses LiteLLM's embedding abstraction to remain vendor-agnostic:

```python
from litellm import embedding

response = embedding(
    model="text-embedding-3-small",  # or any supported model
    input=["text to embed"]
)
vector = response.data[0].embedding
```

**Recommended Models:**

| Model | Dimensions | Cost | Quality | Notes |
|-------|------------|------|---------|-------|
| `openai/text-embedding-3-small` | 1536 | Low | Good | Default choice for MVP |
| `openai/text-embedding-3-large` | 3072 | Medium | Better | If budget allows |
| `cohere/embed-english-v3.0` | 1024 | Low | Good | Alternative provider |
| `voyage/voyage-2` | 1024 | Medium | Excellent | Best for semantic similarity |

**Configuration:**

```python
# ai_service/core/embeddings.py
import os
from litellm import embedding

EMBEDDING_MODEL = os.getenv("EMBEDDING_MODEL", "text-embedding-3-small")
EMBEDDING_DIMENSIONS = int(os.getenv("EMBEDDING_DIMENSIONS", "1536"))

async def embed_text(text: str) -> list[float]:
    response = await embedding(
        model=EMBEDDING_MODEL,
        input=[text]
    )
    return response.data[0].embedding

async def embed_batch(texts: list[str]) -> list[list[float]]:
    response = await embedding(
        model=EMBEDDING_MODEL,
        input=texts
    )
    return [item.embedding for item in response.data]
```

### Dimension Consistency

All collections must use the same embedding dimension. Changing models requires:
1. Re-embedding all vectors
2. Recreating collections with new dimensions

For MVP: Start with 1536 dimensions (OpenAI small), plan for migration path.

---

## 3. Title Embeddings

### What Gets Embedded

For each title, we construct a semantic text representation:

```python
def build_title_embedding_text(title: TitleMetadata) -> str:
    """
    Construct text representation for embedding.
    Prioritizes semantic content over structured data.
    """
    parts = [
        title.name,
        title.synopsis or "",
        f"Genres: {', '.join(title.genres)}",
        f"Themes: {', '.join(title.themes)}",
    ]
    
    # Include creator names for style similarity
    if title.directors:
        parts.append(f"Directed by {', '.join(title.directors)}")
    if title.studios:
        parts.append(f"By {', '.join(title.studios)}")
    
    # Include tone/mood indicators if available
    if title.content_warnings:
        parts.append(f"Contains: {', '.join(title.content_warnings)}")
    
    return "\n".join(parts)
```

**Example Output:**

```
Vinland Saga
A young Viking named Thorfinn joins a band of mercenaries to avenge his father's death at the hands of their leader, Askeladd, while navigating the brutal reality of war and questioning the nature of a true warrior.
Genres: Action, Adventure, Drama
Themes: Revenge, Coming of Age, War, Historical
Directed by Shuhei Yabuta
By Wit Studio
Contains: Violence, Death
```

### Batch Processing Strategy

Titles are embedded in batches to optimize API costs and throughput:

```python
BATCH_SIZE = 100  # Adjust based on API limits

async def embed_titles_batch(titles: list[TitleMetadata]) -> list[TitleVector]:
    texts = [build_title_embedding_text(t) for t in titles]
    embeddings = await embed_batch(texts)
    
    return [
        TitleVector(
            unified_id=title.unified_id,
            vector=embedding,
            payload={
                "unified_id": title.unified_id,
                "name": title.name,
                "type": title.type,
                "genres": title.genres,
                "year": title.year,
            }
        )
        for title, embedding in zip(titles, embeddings)
    ]
```

### Update Triggers

| Trigger | Action |
|---------|--------|
| New title indexed from provider | Queue embedding job |
| Metadata enriched (themes added) | Re-embed title |
| Bulk import (initial ingestion) | Batch embed all |

---

## 4. Preference Embeddings

### Extracting Preference Text

Preferences are extracted from conversations by the Memory Agent and stored via Mem0:

```python
# Preference types and their text representations
PREFERENCE_TEMPLATES = {
    "genre_like": "User enjoys {value} genre content",
    "genre_dislike": "User dislikes {value} genre content",
    "theme_like": "User enjoys stories with {value} themes",
    "theme_dislike": "User avoids stories with {value}",
    "pacing": "User prefers {value} pacing",
    "creator_like": "User appreciates work by {value}",
    "tone": "User enjoys {value} tone and mood",
    "avoid": "User wants to avoid {value}",
}

def build_preference_embedding_text(pref: Preference) -> str:
    template = PREFERENCE_TEMPLATES.get(pref.type, "User preference: {value}")
    return template.format(value=pref.value)
```

**Examples:**

| Raw Preference | Embedding Text |
|---------------|----------------|
| `{type: "theme_like", value: "revenge"}` | "User enjoys stories with revenge themes" |
| `{type: "pacing", value: "slow-burn"}` | "User prefers slow-burn pacing" |
| `{type: "avoid", value: "isekai with overpowered protagonists"}` | "User wants to avoid isekai with overpowered protagonists" |

### Confidence-Weighted Updates

Preferences have confidence scores that affect retrieval:

```python
async def upsert_preference(
    user_id: str,
    preference: Preference,
    client: QdrantClient
):
    text = build_preference_embedding_text(preference)
    vector = await embed_text(text)
    
    point = models.PointStruct(
        id=preference.id,  # UUID
        vector=vector,
        payload={
            "user_id": user_id,
            "type": preference.type,
            "value": preference.value,
            "confidence": preference.confidence,
            "source": "conversation",
            "created_at": preference.created_at.isoformat(),
        }
    )
    
    await client.upsert(
        collection_name="preferences",
        points=[point]
    )
```

### User Preference Vector Composition

For matching user taste to titles, compose a single "taste vector":

```python
async def get_user_taste_vector(
    user_id: str,
    client: QdrantClient
) -> list[float]:
    """
    Retrieve user preferences and compose a weighted average vector.
    Higher confidence preferences have more influence.
    """
    results = await client.scroll(
        collection_name="preferences",
        scroll_filter=models.Filter(
            must=[
                models.FieldCondition(
                    key="user_id",
                    match=models.MatchValue(value=user_id)
                )
            ]
        ),
        limit=50,
        with_vectors=True
    )
    
    if not results[0]:
        return None
    
    # Weighted average by confidence
    total_weight = 0
    weighted_sum = [0.0] * EMBEDDING_DIMENSIONS
    
    for point in results[0]:
        confidence = point.payload.get("confidence", 0.5)
        weight = confidence ** 2  # Square to emphasize high-confidence
        
        for i, val in enumerate(point.vector):
            weighted_sum[i] += val * weight
        total_weight += weight
    
    return [v / total_weight for v in weighted_sum]
```

---

## 5. Conversation Embeddings

### Chunking Strategy

Conversations are chunked for RAG retrieval, enabling Milo to recall relevant past discussions:

```python
from dataclasses import dataclass
from typing import List

@dataclass
class ConversationChunk:
    chunk_id: str
    conversation_id: str
    user_id: str
    text: str
    turn_start: int  # First message turn in chunk
    turn_end: int    # Last message turn in chunk
    timestamp: datetime
    topics: list[str]  # Extracted topics for filtering

def chunk_conversation(
    conversation: Conversation,
    max_tokens: int = 500,
    overlap_turns: int = 1
) -> list[ConversationChunk]:
    """
    Chunk conversation by topic shifts or token limits.
    Overlap ensures context continuity.
    """
    chunks = []
    current_chunk_messages = []
    current_tokens = 0
    
    for i, message in enumerate(conversation.messages):
        message_tokens = estimate_tokens(message.content)
        
        if current_tokens + message_tokens > max_tokens and current_chunk_messages:
            # Save current chunk
            chunks.append(create_chunk(
                conversation,
                current_chunk_messages,
                turn_start=current_chunk_messages[0].turn,
                turn_end=current_chunk_messages[-1].turn
            ))
            
            # Start new chunk with overlap
            current_chunk_messages = current_chunk_messages[-overlap_turns:]
            current_tokens = sum(estimate_tokens(m.content) for m in current_chunk_messages)
        
        current_chunk_messages.append(message)
        current_tokens += message_tokens
    
    # Don't forget the last chunk
    if current_chunk_messages:
        chunks.append(create_chunk(
            conversation,
            current_chunk_messages,
            turn_start=current_chunk_messages[0].turn,
            turn_end=current_chunk_messages[-1].turn
        ))
    
    return chunks

def create_chunk(
    conversation: Conversation,
    messages: list[Message],
    turn_start: int,
    turn_end: int
) -> ConversationChunk:
    """Format messages into embeddable text."""
    text_parts = []
    for msg in messages:
        role = "User" if msg.role == "user" else "Milo"
        text_parts.append(f"{role}: {msg.content}")
    
    return ConversationChunk(
        chunk_id=str(uuid4()),
        conversation_id=conversation.id,
        user_id=conversation.user_id,
        text="\n".join(text_parts),
        turn_start=turn_start,
        turn_end=turn_end,
        timestamp=messages[-1].timestamp,
        topics=extract_topics(messages)  # LLM-based topic extraction
    )
```

### Retrieval for Context Injection

When generating a response, retrieve relevant past conversations:

```python
async def retrieve_relevant_context(
    user_id: str,
    current_query: str,
    client: QdrantClient,
    limit: int = 5,
    min_score: float = 0.7
) -> list[ConversationChunk]:
    """
    Find past conversation chunks relevant to current query.
    Used for memory injection in chat agent.
    """
    query_vector = await embed_text(current_query)
    
    results = await client.search(
        collection_name="conversations",
        query_vector=query_vector,
        query_filter=models.Filter(
            must=[
                models.FieldCondition(
                    key="user_id",
                    match=models.MatchValue(value=user_id)
                )
            ]
        ),
        limit=limit,
        score_threshold=min_score
    )
    
    return [
        ConversationChunk(
            chunk_id=r.id,
            text=r.payload["text"],
            timestamp=datetime.fromisoformat(r.payload["timestamp"]),
            **r.payload
        )
        for r in results
    ]
```

### Retention Policy

| Retention | Policy |
|-----------|--------|
| Active conversations | Embed immediately on end |
| Recent (< 30 days) | Full retention |
| Older (30-90 days) | Keep high-relevance chunks only |
| Archived (> 90 days) | Summarize and re-embed as single chunk |

---

## 6. Qdrant Collection Design

### Collection Definitions

```python
from qdrant_client import QdrantClient, models

async def initialize_collections(client: QdrantClient):
    """Create all required collections with appropriate configs."""
    
    # Titles collection
    await client.create_collection(
        collection_name="titles",
        vectors_config=models.VectorParams(
            size=EMBEDDING_DIMENSIONS,
            distance=models.Distance.COSINE
        )
    )
    
    # Create payload indexes for filtering
    await client.create_payload_index(
        collection_name="titles",
        field_name="type",
        field_schema=models.PayloadSchemaType.KEYWORD
    )
    await client.create_payload_index(
        collection_name="titles",
        field_name="genres",
        field_schema=models.PayloadSchemaType.KEYWORD
    )
    await client.create_payload_index(
        collection_name="titles",
        field_name="year",
        field_schema=models.PayloadSchemaType.INTEGER
    )
    
    # Preferences collection
    await client.create_collection(
        collection_name="preferences",
        vectors_config=models.VectorParams(
            size=EMBEDDING_DIMENSIONS,
            distance=models.Distance.COSINE
        )
    )
    
    await client.create_payload_index(
        collection_name="preferences",
        field_name="user_id",
        field_schema=models.PayloadSchemaType.KEYWORD
    )
    await client.create_payload_index(
        collection_name="preferences",
        field_name="confidence",
        field_schema=models.PayloadSchemaType.FLOAT
    )
    
    # Conversations collection
    await client.create_collection(
        collection_name="conversations",
        vectors_config=models.VectorParams(
            size=EMBEDDING_DIMENSIONS,
            distance=models.Distance.COSINE
        )
    )
    
    await client.create_payload_index(
        collection_name="conversations",
        field_name="user_id",
        field_schema=models.PayloadSchemaType.KEYWORD
    )
    await client.create_payload_index(
        collection_name="conversations",
        field_name="timestamp",
        field_schema=models.PayloadSchemaType.DATETIME
    )
```

### Payload Schemas

**titles:**
```json
{
  "unified_id": "ut_001",
  "name": "Vinland Saga",
  "type": "anime",
  "genres": ["Action", "Adventure", "Drama"],
  "themes": ["Revenge", "War"],
  "year": 2019,
  "anilist_id": 101348,
  "tmdb_id": null
}
```

**preferences:**
```json
{
  "user_id": "user_uuid",
  "type": "theme_like",
  "value": "revenge",
  "confidence": 0.9,
  "source": "conversation",
  "created_at": "2026-01-15T10:30:00Z"
}
```

**conversations:**
```json
{
  "user_id": "user_uuid",
  "conversation_id": "conv_uuid",
  "text": "User: I really enjoyed Vinland Saga...\nMilo: That makes sense given...",
  "turn_start": 1,
  "turn_end": 4,
  "timestamp": "2026-01-15T10:30:00Z",
  "topics": ["vinland saga", "revenge anime", "recommendations"]
}
```

---

## 7. Semantic Search Patterns

### Pattern 1: "Find Similar to X"

User asks: *"Something like Cowboy Bebop but darker"*

```python
async def find_similar_titles(
    reference_title_id: str,
    modifier_text: str,  # "but darker"
    client: QdrantClient,
    limit: int = 10
) -> list[TitleResult]:
    # Get reference title vector
    reference = await client.retrieve(
        collection_name="titles",
        ids=[reference_title_id],
        with_vectors=True
    )
    reference_vector = reference[0].vector
    
    # Embed the modifier
    modifier_vector = await embed_text(modifier_text)
    
    # Combine vectors (simple average, could be weighted)
    combined_vector = [
        (r + m) / 2 
        for r, m in zip(reference_vector, modifier_vector)
    ]
    
    # Search with combined intent
    results = await client.search(
        collection_name="titles",
        query_vector=combined_vector,
        limit=limit + 1  # +1 to exclude reference
    )
    
    # Filter out the reference title
    return [r for r in results if r.id != reference_title_id][:limit]
```

### Pattern 2: Preference-to-Title Matching

Match user's taste profile against title corpus:

```python
async def recommend_from_preferences(
    user_id: str,
    exclude_watched: list[str],
    client: QdrantClient,
    limit: int = 20
) -> list[TitleResult]:
    # Get composed taste vector
    taste_vector = await get_user_taste_vector(user_id, client)
    
    if not taste_vector:
        return []  # No preferences yet
    
    # Search titles, excluding already watched
    results = await client.search(
        collection_name="titles",
        query_vector=taste_vector,
        query_filter=models.Filter(
            must_not=[
                models.FieldCondition(
                    key="unified_id",
                    match=models.MatchAny(any=exclude_watched)
                )
            ]
        ),
        limit=limit
    )
    
    return results
```

### Pattern 3: Conversation Context Retrieval

RAG for injecting relevant past context:

```python
async def build_context_window(
    user_id: str,
    current_message: str,
    recent_messages: list[Message],  # Last N messages in current conversation
    client: QdrantClient
) -> str:
    """
    Build context window for LLM prompt.
    Combines recent conversation + relevant past context.
    """
    # Retrieve relevant past conversations
    past_context = await retrieve_relevant_context(
        user_id=user_id,
        current_query=current_message,
        client=client,
        limit=3,
        min_score=0.75
    )
    
    context_parts = []
    
    if past_context:
        context_parts.append("## Relevant Past Conversations")
        for chunk in past_context:
            days_ago = (datetime.now() - chunk.timestamp).days
            context_parts.append(f"[{days_ago} days ago]")
            context_parts.append(chunk.text)
            context_parts.append("")
    
    context_parts.append("## Current Conversation")
    for msg in recent_messages[-10:]:  # Last 10 messages
        role = "User" if msg.role == "user" else "Milo"
        context_parts.append(f"{role}: {msg.content}")
    
    return "\n".join(context_parts)
```

### Pattern 4: Hybrid Search (Vector + Metadata)

Combine semantic similarity with structured filters:

```python
async def search_titles_hybrid(
    query: str,
    filters: dict,  # {"type": "anime", "year_min": 2020}
    client: QdrantClient,
    limit: int = 20
) -> list[TitleResult]:
    query_vector = await embed_text(query)
    
    filter_conditions = []
    
    if "type" in filters:
        filter_conditions.append(
            models.FieldCondition(
                key="type",
                match=models.MatchValue(value=filters["type"])
            )
        )
    
    if "genres" in filters:
        filter_conditions.append(
            models.FieldCondition(
                key="genres",
                match=models.MatchAny(any=filters["genres"])
            )
        )
    
    if "year_min" in filters:
        filter_conditions.append(
            models.FieldCondition(
                key="year",
                range=models.Range(gte=filters["year_min"])
            )
        )
    
    results = await client.search(
        collection_name="titles",
        query_vector=query_vector,
        query_filter=models.Filter(must=filter_conditions) if filter_conditions else None,
        limit=limit
    )
    
    return results
```

---

## 8. Indexing Pipeline

### 8.1 Pipeline Architecture

```
┌─────────────────────────────────────────────────────────────────────┐
│                        Trigger Sources                               │
│                                                                     │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐                 │
│  │  Provider   │  │   Title     │  │Conversation │                 │
│  │    Sync     │  │  Metadata   │  │    End      │                 │
│  │   Worker    │  │   Update    │  │             │                 │
│  └──────┬──────┘  └──────┬──────┘  └──────┬──────┘                 │
└─────────┼────────────────┼────────────────┼─────────────────────────┘
          │                │                │
          ▼                ▼                ▼
┌─────────────────────────────────────────────────────────────────────┐
│                    Redis Stream: jobs:embeddings                     │
│                                                                     │
│  Message: {job_id, type, payload, priority, created_at}             │
└─────────────────────────────────────────────────────────────────────┘
          │
          ▼
┌─────────────────────────────────────────────────────────────────────┐
│                     Embedding Worker                                 │
│                                                                     │
│  ┌─────────────────────────────────────────────────────────────┐   │
│  │                    Job Router                                │   │
│  │                                                              │   │
│  │  type: "title"       → TitleEmbeddingHandler                 │   │
│  │  type: "preference"  → PreferenceEmbeddingHandler            │   │
│  │  type: "conversation"→ ConversationEmbeddingHandler          │   │
│  └─────────────────────────────────────────────────────────────┘   │
│                              │                                      │
│              ┌───────────────┼───────────────┐                     │
│              ▼               ▼               ▼                     │
│  ┌─────────────────┐ ┌─────────────────┐ ┌─────────────────┐      │
│  │  Embed via      │ │  Build Qdrant   │ │  Upsert to      │      │
│  │  LiteLLM        │ │  PointStruct    │ │  Collection     │      │
│  └─────────────────┘ └─────────────────┘ └─────────────────┘      │
└─────────────────────────────────────────────────────────────────────┘
```

### 8.2 Job Message Format

```python
@dataclass
class EmbeddingJob:
    job_id: str
    type: Literal["title", "preference", "conversation"]
    payload: dict
    priority: int = 5  # 1 = highest, 10 = lowest
    created_at: datetime = field(default_factory=datetime.utcnow)
    retry_count: int = 0
    max_retries: int = 3

# Title embedding job
{
    "job_id": "emb_001",
    "type": "title",
    "payload": {
        "unified_id": "ut_001",
        "name": "Vinland Saga",
        "synopsis": "...",
        "genres": ["Action", "Drama"],
        "themes": ["Revenge"],
        "directors": ["Shuhei Yabuta"]
    },
    "priority": 5
}

# Preference embedding job
{
    "job_id": "emb_002",
    "type": "preference",
    "payload": {
        "preference_id": "pref_001",
        "user_id": "user_uuid",
        "type": "theme_like",
        "value": "revenge",
        "confidence": 0.9
    },
    "priority": 3  # Higher priority than titles
}

# Conversation embedding job
{
    "job_id": "emb_003",
    "type": "conversation",
    "payload": {
        "conversation_id": "conv_001",
        "user_id": "user_uuid",
        "messages": [...]
    },
    "priority": 7  # Lower priority, can be batched
}
```

### 8.3 Worker Implementation

```python
# ai_service/workers/embedding_worker.py

import asyncio
from redis.asyncio import Redis
from qdrant_client import AsyncQdrantClient

class EmbeddingWorker:
    def __init__(
        self,
        redis: Redis,
        qdrant: AsyncQdrantClient,
        stream: str = "jobs:embeddings",
        group: str = "embedding_workers",
        consumer: str = None
    ):
        self.redis = redis
        self.qdrant = qdrant
        self.stream = stream
        self.group = group
        self.consumer = consumer or f"worker_{uuid4().hex[:8]}"
        
        self.handlers = {
            "title": self.handle_title,
            "preference": self.handle_preference,
            "conversation": self.handle_conversation,
        }
    
    async def run(self):
        """Main worker loop."""
        # Ensure consumer group exists
        try:
            await self.redis.xgroup_create(
                self.stream, self.group, id="0", mkstream=True
            )
        except Exception:
            pass  # Group already exists
        
        while True:
            messages = await self.redis.xreadgroup(
                self.group,
                self.consumer,
                {self.stream: ">"},
                count=10,
                block=5000
            )
            
            for stream_name, stream_messages in messages:
                for msg_id, data in stream_messages:
                    await self.process_message(msg_id, data)
    
    async def process_message(self, msg_id: str, data: dict):
        """Process a single embedding job."""
        job = EmbeddingJob(**json.loads(data["payload"]))
        handler = self.handlers.get(job.type)
        
        if not handler:
            logger.error(f"Unknown job type: {job.type}")
            await self.redis.xack(self.stream, self.group, msg_id)
            return
        
        try:
            await handler(job)
            await self.redis.xack(self.stream, self.group, msg_id)
            logger.info(f"Completed embedding job: {job.job_id}")
            
        except Exception as e:
            if job.retry_count < job.max_retries:
                # Re-queue with incremented retry
                job.retry_count += 1
                await self.enqueue_job(job)
                await self.redis.xack(self.stream, self.group, msg_id)
                logger.warning(f"Retrying job {job.job_id}: {e}")
            else:
                # Move to dead letter queue
                await self.move_to_dlq(job, str(e))
                await self.redis.xack(self.stream, self.group, msg_id)
                logger.error(f"Job {job.job_id} failed permanently: {e}")
    
    async def handle_title(self, job: EmbeddingJob):
        """Embed and upsert a title."""
        payload = job.payload
        text = build_title_embedding_text(TitleMetadata(**payload))
        vector = await embed_text(text)
        
        point = models.PointStruct(
            id=payload["unified_id"],
            vector=vector,
            payload={
                "unified_id": payload["unified_id"],
                "name": payload["name"],
                "type": payload.get("type", "unknown"),
                "genres": payload.get("genres", []),
                "year": payload.get("year"),
            }
        )
        
        await self.qdrant.upsert(
            collection_name="titles",
            points=[point]
        )
    
    async def handle_preference(self, job: EmbeddingJob):
        """Embed and upsert a preference."""
        payload = job.payload
        pref = Preference(**payload)
        text = build_preference_embedding_text(pref)
        vector = await embed_text(text)
        
        point = models.PointStruct(
            id=payload["preference_id"],
            vector=vector,
            payload={
                "user_id": payload["user_id"],
                "type": payload["type"],
                "value": payload["value"],
                "confidence": payload["confidence"],
                "created_at": datetime.utcnow().isoformat(),
            }
        )
        
        await self.qdrant.upsert(
            collection_name="preferences",
            points=[point]
        )
    
    async def handle_conversation(self, job: EmbeddingJob):
        """Chunk, embed, and upsert a conversation."""
        payload = job.payload
        conversation = Conversation(**payload)
        chunks = chunk_conversation(conversation)
        
        points = []
        for chunk in chunks:
            vector = await embed_text(chunk.text)
            points.append(models.PointStruct(
                id=chunk.chunk_id,
                vector=vector,
                payload={
                    "user_id": chunk.user_id,
                    "conversation_id": chunk.conversation_id,
                    "text": chunk.text,
                    "timestamp": chunk.timestamp.isoformat(),
                    "topics": chunk.topics,
                }
            ))
        
        if points:
            await self.qdrant.upsert(
                collection_name="conversations",
                points=points
            )
```

### 8.4 Batch Processing for Initial Load

For initial title corpus loading (e.g., from AniList top anime):

```python
async def batch_embed_titles(
    titles: list[TitleMetadata],
    qdrant: AsyncQdrantClient,
    batch_size: int = 100
):
    """
    Batch process titles for initial load.
    More efficient than individual jobs.
    """
    for i in range(0, len(titles), batch_size):
        batch = titles[i:i + batch_size]
        
        # Batch embed
        texts = [build_title_embedding_text(t) for t in batch]
        vectors = await embed_batch(texts)
        
        # Batch upsert
        points = [
            models.PointStruct(
                id=title.unified_id,
                vector=vector,
                payload={
                    "unified_id": title.unified_id,
                    "name": title.name,
                    "type": title.type,
                    "genres": title.genres,
                    "year": title.year,
                }
            )
            for title, vector in zip(batch, vectors)
        ]
        
        await qdrant.upsert(
            collection_name="titles",
            points=points
        )
        
        logger.info(f"Indexed titles {i} to {i + len(batch)}")
```

---

## 9. Operational Considerations

### 9.1 Cost Estimation

**Embedding API Costs (OpenAI text-embedding-3-small):**

| Item | Volume (MVP) | Tokens/Item | Cost |
|------|--------------|-------------|------|
| Title embeddings | 50,000 | ~200 | ~$1.00 |
| Preference embeddings | 10/user × 1,000 users | ~30 | ~$0.03 |
| Conversation chunks | 100/user × 1,000 users | ~400 | ~$4.00 |

**Total estimated MVP cost:** ~$5/month for embeddings

### 9.2 Qdrant Resource Estimation

**Memory Requirements:**

| Collection | Vectors | Dimensions | ~Memory |
|------------|---------|------------|---------|
| titles | 50,000 | 1536 | ~300 MB |
| preferences | 10,000 | 1536 | ~60 MB |
| conversations | 100,000 | 1536 | ~600 MB |

**Total:** ~1 GB RAM for vector data + overhead

**Recommendation:** Start with 2 GB RAM allocation for Qdrant container.

### 9.3 Monitoring Points

| Metric | Alert Threshold | Action |
|--------|-----------------|--------|
| Embedding queue depth | > 1000 jobs | Scale workers |
| Embedding latency (p95) | > 2s | Check LLM provider |
| Qdrant query latency | > 100ms | Check index health |
| Failed embedding jobs | > 5% | Investigate errors |
| Collection size growth | > 10%/week | Plan capacity |

### 9.4 Maintenance Tasks

| Task | Frequency | Purpose |
|------|-----------|---------|
| Conversation pruning | Weekly | Remove old, low-relevance chunks |
| Index optimization | Monthly | Qdrant collection compaction |
| Model evaluation | Quarterly | Test newer embedding models |
| Backup collections | Daily | Disaster recovery |

### 9.5 Migration Path

When switching embedding models:

1. Create new collections with suffix (e.g., `titles_v2`)
2. Re-embed entire corpus in background
3. Validate search quality with test queries
4. Atomic swap: rename collections
5. Delete old collections after validation period

---

## Related Documents

- [ARCHITECTURE.md](./ARCHITECTURE.md) — System architecture overview
- SCHEMA.md (future) — PostgreSQL schema definitions
- API.md (future) — REST endpoint specifications

---

*This document covers vector embedding strategy, collection design, and indexing pipeline. Implementation details may evolve based on production learnings.*
