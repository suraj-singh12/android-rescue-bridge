package rendezvous

// Message bodies for the R0.8 mailbox fallback.

// FbList asks the phone for a listing.
type FbList struct {
	Scopes []string `json:"scopes,omitempty"`
	Exts   []string `json:"exts,omitempty"` // lower-case extensions with dot; empty = all
	Max    int      `json:"max"`
}

// FbListing describes the attached encrypted listing.
type FbListing struct {
	SHA256    string `json:"sha"`
	Count     int    `json:"count"`
	Truncated bool   `json:"truncated"`
}

// FbItem names one file and the offset to send from.
type FbItem struct {
	Scope  string `json:"scope"`
	Path   string `json:"path"`
	Offset int64  `json:"offset"`
	Size   int64  `json:"size"`
	Mtime  int64  `json:"mtime"`
}

// FbGet asks for files.
type FbGet struct {
	Items []FbItem `json:"items"`
}

// FbChunk describes one attached encrypted chunk.
type FbChunk struct {
	FbItem
	Len     int    `json:"len"`
	SHA256  string `json:"sha"`            // of the ciphertext
	FileSHA string `json:"file,omitempty"` // of the whole file, on the last chunk
}

// FbError reports that one file cannot be sent.
type FbError struct {
	Scope string `json:"scope"`
	Path  string `json:"path"`
	Code  string `json:"code"`
}

// FbPause says the phone stopped sending for now.
type FbPause struct {
	Reason string `json:"reason"` // budget | pacing | conditions
	After  int64  `json:"after"`  // unix ms when the phone may send again
}

// Wake carries a UnifiedPush endpoint and Web Push keys (RFC 8291) so the
// computer can wake the phone at once.
type Wake struct {
	Endpoint string `json:"endpoint,omitempty"` // empty: wake disabled
	P256dh   string `json:"p256dh,omitempty"`   // base64url uncompressed P-256 point
	Auth     string `json:"auth,omitempty"`     // base64url 16 bytes
}

// FileLabel binds a chunk to its file and offset.
func FileLabel(scope, path string, offset int64) string {
	return scope + "\x00" + path + "\x00" + itoa(offset)
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// Fallback limits, chosen well inside ntfy.sh's published per-visitor
// limits (2 MB per attachment, 20 MB stored for 3 h, 200 MB per day,
// 250 messages per day).
const (
	FbChunkSize  = 1536 * 1024     // plaintext bytes per attachment
	FbPerWindow  = 16 << 20        // bytes per 3 hours (stored-attachment limit 20 MB)
	FbPerDay     = 96 << 20        // bytes per day (bandwidth limit 200 MB)
	FbMaxFile    = 64 << 20        // larger files wait for a direct path
	FbPaceMs     = 3 * 3600 * 1000 // the stored-attachment window
	FbMsgsPerDay = 120             // of 250 messages per day, leaving room for check-ins
)
