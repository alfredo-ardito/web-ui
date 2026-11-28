package models

// StreamingBackendType names the backend a file was served from. It is the
// key of the cache index.
type StreamingBackendType string

const (
	StreamingBackendTypeWebtor StreamingBackendType = "webtor"
)
