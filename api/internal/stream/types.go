package stream

// Job type constants
const (
	JobTypeChatRespond       = "chat.respond"
	JobTypeExtractMemory     = "memory.extract"
	JobTypeGenerateEmbedding = "embedding.generate"
	JobTypeProviderImport    = "provider.import"
	JobTypeWatchLog          = "watch.log"
)

// Job represents an async job to be processed
type Job struct {
	Type string
	Data map[string]any
}

// JobResult is returned after job completion
type JobResult struct {
	JobID   string
	Success bool
	Error   string
	Data    map[string]any
}
