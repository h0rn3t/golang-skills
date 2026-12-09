package shares

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"io"
	"net/http"
	"strconv"
	"time"
)

// webhookTolerance is how far X-Timestamp may be from the server clock.
const webhookTolerance = 5 * time.Minute

// storageHook applies the storage provider's restore event. The provider
// signs the timestamp and the body with the shared webhook key.
func (s *Server) storageHook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		http.Error(w, "body too large", http.StatusRequestEntityTooLarge)
		return
	}
	ts := r.Header.Get("X-Timestamp")
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || s.now().Sub(time.Unix(unix, 0)).Abs() > webhookTolerance {
		http.Error(w, "stale or missing timestamp", http.StatusUnauthorized)
		return
	}
	mac := hmac.New(sha256.New, s.webhookKey)
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	sig, err := hex.DecodeString(r.Header.Get("X-Signature"))
	if err != nil || !hmac.Equal(sig, mac.Sum(nil)) {
		http.Error(w, "bad signature", http.StatusUnauthorized)
		return
	}

	var ev struct {
		Event   string `json:"event"`
		Version int    `json:"version"`
	}
	if err := json.Unmarshal(body, &ev); err != nil || ev.Event != "restored" {
		http.Error(w, "unsupported event", http.StatusBadRequest)
		return
	}
	if err := s.store.Restore(r.URL.Query().Get("doc"), ev.Version); err != nil {
		http.Error(w, "document or version not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
