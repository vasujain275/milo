package metadata

import (
	"fmt"
	"time"
)

const (
	// TTLs
	MetadataTTL = 24 * time.Hour // Individual title metadata
)

// RedisKey generates the Redis cache key for metadata.
func RedisKey(provider, providerID, titleType string) string {
	return fmt.Sprintf("metadata:%s:%s:%s", provider, providerID, titleType)
}
