package test

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/ncarlier/webhookd/pkg/assert"
	"github.com/ncarlier/webhookd/pkg/middleware/signature"
	"github.com/ncarlier/webhookd/pkg/truststore"
)

func TestEd5519Signature(t *testing.T) {
	signature.ResetReplayCache()

	pubkey, privkey, err := ed25519.GenerateKey(rand.Reader)
	assert.Nil(t, err, "")

	ts := &truststore.InMemoryTrustStore{
		Keys: map[string]crypto.PublicKey{
			"default": pubkey,
		},
	}

	createSignedRequest := func(body, timestamp string) *http.Request {
		req, err := http.NewRequest("POST", "/", bytes.NewBufferString(body))
		assert.Nil(t, err, "")

		var msg bytes.Buffer
		msg.WriteString(timestamp)
		msg.WriteString(body)
		s := ed25519.Sign(privkey, msg.Bytes())
		req.Header.Set("X-Signature-Ed25519", hex.EncodeToString(s[:ed25519.SignatureSize]))
		req.Header.Set("X-Signature-Timestamp", timestamp)
		req.Header.Set("Content-Type", "text/plain")
		return req
	}

	body := "this is a test"
	now := time.Now()
	timestamp := strconv.FormatInt(now.Unix(), 10)

	// Valid fresh request
	req := createSignedRequest(body, timestamp)
	err = signature.Ed25519SignatureHandler(req, ts)
	assert.Nil(t, err, "")

	// Replaying the exact same request should fail
	err = signature.Ed25519SignatureHandler(req, ts)
	assert.NotNil(t, err, "")
	assert.Equal(t, "replay attack detected: signature already used", err.Error(), "")

	// Request with timestamp 1 hour in the past should fail
	oldTimestamp := strconv.FormatInt(now.Add(-1*time.Hour).Unix(), 10)
	oldReq := createSignedRequest(body, oldTimestamp)
	err = signature.Ed25519SignatureHandler(oldReq, ts)
	assert.NotNil(t, err, "")
	assert.Equal(t, "signature timestamp is expired or out of bounds", err.Error(), "")

	// Request with timestamp 1 hour in the future should fail
	futureTimestamp := strconv.FormatInt(now.Add(1*time.Hour).Unix(), 10)
	futureReq := createSignedRequest(body, futureTimestamp)
	err = signature.Ed25519SignatureHandler(futureReq, ts)
	assert.NotNil(t, err, "")
	assert.Equal(t, "signature timestamp is expired or out of bounds", err.Error(), "")

	// Request with non-numeric timestamp should fail
	invalidReq := createSignedRequest(body, "invalid-timestamp")
	err = signature.Ed25519SignatureHandler(invalidReq, ts)
	assert.NotNil(t, err, "")
	assert.Equal(t, "invalid signature timestamp", err.Error(), "")

	// Request with milliseconds timestamp within tolerance should pass
	milliTimestamp := strconv.FormatInt(now.UnixMilli(), 10)
	milliReq := createSignedRequest("milli test", milliTimestamp)
	err = signature.Ed25519SignatureHandler(milliReq, ts)
	assert.Nil(t, err, "")
}
