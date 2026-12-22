package signature

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/ncarlier/webhookd/pkg/truststore"
)

const (
	defaultKeyID        = "default"
	xSignatureEd25519   = "X-Signature-Ed25519"
	xSignatureTimestamp = "X-Signature-Timestamp"
)

// DefaultTimestampTolerance defines the maximum allowed clock drift or age for signature timestamps.
var DefaultTimestampTolerance = 5 * time.Minute

type replayCache struct {
	sync.Mutex
	seen map[string]time.Time
}

var defaultReplayCache = &replayCache{
	seen: make(map[string]time.Time),
}

func (c *replayCache) checkAndAdd(sig string, expiry time.Time, now time.Time) bool {
	c.Lock()
	defer c.Unlock()

	// Clean up expired entries
	for k, exp := range c.seen {
		if now.After(exp) {
			delete(c.seen, k)
		}
	}

	if _, exists := c.seen[sig]; exists {
		return false
	}
	c.seen[sig] = expiry
	return true
}

func (c *replayCache) reset() {
	c.Lock()
	defer c.Unlock()
	c.seen = make(map[string]time.Time)
}

// ResetReplayCache clears the seen signatures cache (useful for testing)
func ResetReplayCache() {
	defaultReplayCache.reset()
}

// IsEd25519SignatureRequest test if HTTP headers contains Ed25519 Signature
func IsEd25519SignatureRequest(headers http.Header) bool {
	return headers.Get(xSignatureEd25519) != ""
}

// Ed25519SignatureHandler validate request HTTP signature
func Ed25519SignatureHandler(r *http.Request, ts truststore.TrustStore) error {
	pubkey := ts.GetPublicKey(defaultKeyID)
	if pubkey == nil {
		return fmt.Errorf("public key not found: %s", defaultKeyID)
	}

	key, ok := pubkey.(ed25519.PublicKey)
	if !ok {
		return errors.New("invalid public key: verify the algorithm")
	}

	value := r.Header.Get(xSignatureEd25519)
	timestamp := r.Header.Get(xSignatureTimestamp)
	if value == "" || timestamp == "" {
		return errors.New("missing signature header")
	}

	tsVal, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return errors.New("invalid signature timestamp")
	}

	var reqTime time.Time
	if tsVal > 1e11 {
		reqTime = time.UnixMilli(tsVal)
	} else {
		reqTime = time.Unix(tsVal, 0)
	}

	now := time.Now()
	diff := now.Sub(reqTime)
	if diff > DefaultTimestampTolerance || diff < -DefaultTimestampTolerance {
		return errors.New("signature timestamp is expired or out of bounds")
	}

	sig, err := hex.DecodeString(value)
	if err != nil || len(sig) != ed25519.SignatureSize || sig[63]&224 != 0 {
		return fmt.Errorf("invalid signature format: %s", sig)
	}

	var msg bytes.Buffer
	msg.WriteString(timestamp)

	defer r.Body.Close()
	var body bytes.Buffer

	// Copy the original body back into the request after finishing.
	defer func() {
		r.Body = io.NopCloser(&body)
	}()

	// Copy body into buffers
	_, err = io.Copy(&msg, io.TeeReader(r.Body, &body))
	if err != nil {
		return err
	}

	if !ed25519.Verify(key, msg.Bytes(), sig) {
		return errors.New("invalid signature")
	}

	expiry := reqTime.Add(DefaultTimestampTolerance)
	if now.After(expiry) {
		expiry = now.Add(DefaultTimestampTolerance)
	}
	if !defaultReplayCache.checkAndAdd(value, expiry, now) {
		return errors.New("replay attack detected: signature already used")
	}

	return nil
}
