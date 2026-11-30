package ai

import (
	"time"

	"github.com/gallerygo/backend/internal/integrations/gemini"
)

// PhotoAIAnalysisDoc is the MongoDB document storing complete Gemini vision JSON output per photo.
type PhotoAIAnalysisDoc struct {
	PhotoID         string                     `bson:"photo_id" json:"photo_id"`
	OwnerID         string                     `bson:"owner_id" json:"owner_id"`
	Model           string                     `bson:"model" json:"model"`
	AnalysisVersion int                        `bson:"analysis_version" json:"analysis_version"`
	SourceChecksum  string                     `bson:"source_checksum" json:"source_checksum"`
	Result          gemini.PhotoAnalysisResult `bson:"result" json:"result"`
	CreatedAt       time.Time                  `bson:"created_at" json:"created_at"`
	UpdatedAt       time.Time                  `bson:"updated_at" json:"updated_at"`
}

// AIConversationDoc stores an assistant conversation thread metadata record in MongoDB.
type AIConversationDoc struct {
	ID        string    `bson:"_id" json:"id"`
	OwnerID   string    `bson:"owner_id" json:"owner_id"`
	Title     string    `bson:"title" json:"title"`
	CreatedAt time.Time `bson:"created_at" json:"created_at"`
	UpdatedAt time.Time `bson:"updated_at" json:"updated_at"`
}

// AIMessageDoc stores individual assistant conversation turns and tool traces in MongoDB.
type AIMessageDoc struct {
	ID                  string                 `bson:"_id" json:"id"`
	ConversationID      string                 `bson:"conversation_id" json:"conversation_id"`
	OwnerID             string                 `bson:"owner_id" json:"owner_id"`
	Role                string                 `bson:"role" json:"role"` // "user" | "assistant"
	Content             string                 `bson:"content" json:"content"`
	ToolTraces          []gemini.ToolCallTrace `bson:"tool_traces,omitempty" json:"tool_traces,omitempty"`
	ReferencedPhotos    []map[string]any       `bson:"referenced_photos,omitempty" json:"referenced_photos,omitempty"`
	ReferencedAlbums    []map[string]any       `bson:"referenced_albums,omitempty" json:"referenced_albums,omitempty"`
	PendingConfirmation map[string]any         `bson:"pending_confirmation,omitempty" json:"pending_confirmation,omitempty"`
	CreatedAt           time.Time              `bson:"created_at" json:"created_at"`
}

// AIProcessingLogDoc records worker attempts, durations, and errors in MongoDB (TTL 90d).
type AIProcessingLogDoc struct {
	PhotoID   string    `bson:"photo_id" json:"photo_id"`
	OwnerID   string    `bson:"owner_id" json:"owner_id"`
	JobID     string    `bson:"job_id" json:"job_id"`
	JobType   string    `bson:"job_type" json:"job_type"`
	Status    string    `bson:"status" json:"status"`
	Model     string    `bson:"model,omitempty" json:"model,omitempty"`
	LatencyMs int64     `bson:"latency_ms" json:"latency_ms"`
	Error     string    `bson:"error,omitempty" json:"error,omitempty"`
	CreatedAt time.Time `bson:"created_at" json:"created_at"`
}

// AIUsageLogDoc tracks per-user Gemini API token consumption in MongoDB (TTL 180d).
type AIUsageLogDoc struct {
	OwnerID         string    `bson:"owner_id" json:"owner_id"`
	Operation       string    `bson:"operation" json:"operation"` // "vision_analysis" | "embedding" | "assistant_chat"
	Model           string    `bson:"model" json:"model"`
	PromptTokens    int32     `bson:"prompt_tokens" json:"prompt_tokens"`
	CandidateTokens int32     `bson:"candidate_tokens" json:"candidate_tokens"`
	TotalTokens     int32     `bson:"total_tokens" json:"total_tokens"`
	LatencyMs       int64     `bson:"latency_ms" json:"latency_ms"`
	CreatedAt       time.Time `bson:"created_at" json:"created_at"`
}
