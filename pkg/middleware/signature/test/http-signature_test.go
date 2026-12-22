package test

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-fed/httpsig"
	"github.com/ncarlier/webhookd/pkg/assert"
	"github.com/ncarlier/webhookd/pkg/middleware/signature"
	"github.com/ncarlier/webhookd/pkg/truststore"
)

func assertSigner(t *testing.T) httpsig.Signer {
	return assertSignerWithHeaders(t, []string{httpsig.RequestTarget, "date"})
}

func assertSignerWithHeaders(t *testing.T, headers []string) httpsig.Signer {
	prefs := []httpsig.Algorithm{httpsig.RSA_SHA256}
	digestAlgorithm := httpsig.DigestSha256
	signer, _, err := httpsig.NewSigner(prefs, digestAlgorithm, headers, httpsig.Signature, 0)
	assert.Nil(t, err, "")
	return signer
}

func TestHTTPSignature(t *testing.T) {
	signature.ResetReplayCache()

	privkey, err := rsa.GenerateKey(rand.Reader, 2048)
	assert.Nil(t, err, "")
	pubkey := &privkey.PublicKey

	ts := &truststore.InMemoryTrustStore{
		Keys: map[string]crypto.PublicKey{
			"default": pubkey,
		},
	}

	signer := assertSigner(t)
	var body []byte
	req, err := http.NewRequest("GET", "/", http.NoBody)
	assert.Nil(t, err, "")
	req.Header.Add("date", time.Now().UTC().Format(http.TimeFormat))
	err = signer.SignRequest(privkey, "default", req, body)
	assert.Nil(t, err, "")

	err = signature.HTTPSignatureHandler(req, ts)
	assert.Nil(t, err, "")
}

func TestHTTPSignatureWithBodyAndDigest(t *testing.T) {
	signature.ResetReplayCache()

	privkey, err := rsa.GenerateKey(rand.Reader, 2048)
	assert.Nil(t, err, "")
	pubkey := &privkey.PublicKey

	ts := &truststore.InMemoryTrustStore{
		Keys: map[string]crypto.PublicKey{
			"default": pubkey,
		},
	}

	signer := assertSignerWithHeaders(t, []string{httpsig.RequestTarget, "date", "digest"})
	body := []byte("release-1.2")
	req, err := http.NewRequest("POST", "/deploy", bytes.NewReader(body))
	assert.Nil(t, err, "")
	req.Header.Add("date", time.Now().UTC().Format(http.TimeFormat))

	err = signer.SignRequest(privkey, "default", req, body)
	assert.Nil(t, err, "")

	capturedDate := req.Header.Get("Date")
	capturedDigest := req.Header.Get("Digest")
	capturedSig := req.Header.Get("Signature")

	// 1. Legitimate request succeeds
	err = signature.HTTPSignatureHandler(req, ts)
	assert.Nil(t, err, "")

	// Verify request body is still readable after verification
	readBody, err := io.ReadAll(req.Body)
	assert.Nil(t, err, "")
	assert.Equal(t, string(body), string(readBody), "")

	// 2. Replay of the exact same request should fail
	replayedReq, err := http.NewRequest("POST", "/deploy", bytes.NewReader(body))
	assert.Nil(t, err, "")
	replayedReq.Header.Set("Date", capturedDate)
	replayedReq.Header.Set("Digest", capturedDigest)
	replayedReq.Header.Set("Signature", capturedSig)
	err = signature.HTTPSignatureHandler(replayedReq, ts)
	assert.NotNil(t, err, "")
	assert.Equal(t, "replay attack detected: signature already used", err.Error(), "")

	// 3. Attacker body tampering: keep captured Date, Digest, Signature but send evil body
	evilBody := []byte("release-evil")
	evilReq, err := http.NewRequest("POST", "/deploy", bytes.NewReader(evilBody))
	assert.Nil(t, err, "")
	evilReq.Header.Set("Date", capturedDate)
	evilReq.Header.Set("Digest", capturedDigest)
	evilReq.Header.Set("Signature", capturedSig)
	err = signature.HTTPSignatureHandler(evilReq, ts)
	assert.NotNil(t, err, "")
	assert.Equal(t, "digest mismatch: request body does not match digest header", err.Error(), "")

	// 4. Attacker changes Digest header to match evil body (signature verification fails)
	signature.ResetReplayCache()
	tamperedDigestReq, err := http.NewRequest("POST", "/deploy", bytes.NewReader(evilBody))
	assert.Nil(t, err, "")
	tamperedDigestReq.Header.Set("Date", capturedDate)
	tamperedDigestReq.Header.Set("Digest", "SHA-256=invalidhashvalue")
	tamperedDigestReq.Header.Set("Signature", capturedSig)
	err = signature.HTTPSignatureHandler(tamperedDigestReq, ts)
	assert.NotNil(t, err, "")
	assert.True(t, strings.Contains(err.Error(), "crypto/rsa: verification error"), "")

	// 5. Body present without digest in signed headers should be rejected
	signature.ResetReplayCache()
	signerWithoutDigest := assertSignerWithHeaders(t, []string{httpsig.RequestTarget, "date"})
	noDigestSignReq, err := http.NewRequest("POST", "/deploy", bytes.NewReader(body))
	assert.Nil(t, err, "")
	noDigestSignReq.Header.Add("date", time.Now().UTC().Format(http.TimeFormat))
	err = signerWithoutDigest.SignRequest(privkey, "default", noDigestSignReq, nil)
	assert.Nil(t, err, "")
	err = signature.HTTPSignatureHandler(noDigestSignReq, ts)
	assert.NotNil(t, err, "")
	assert.Equal(t, "digest header must be signed when body is present", err.Error(), "")

	// 6. Request with expired Date header (> 5 minutes ago)
	signature.ResetReplayCache()
	oldDate := time.Now().Add(-1 * time.Hour).UTC().Format(http.TimeFormat)
	oldReq, err := http.NewRequest("POST", "/deploy", bytes.NewReader(body))
	assert.Nil(t, err, "")
	oldReq.Header.Add("date", oldDate)
	err = signer.SignRequest(privkey, "default", oldReq, body)
	assert.Nil(t, err, "")
	err = signature.HTTPSignatureHandler(oldReq, ts)
	assert.NotNil(t, err, "")
	assert.Equal(t, "date header is expired or out of bounds", err.Error(), "")

	// 7. Request with future Date header (> 5 minutes in future)
	signature.ResetReplayCache()
	futureDate := time.Now().Add(1 * time.Hour).UTC().Format(http.TimeFormat)
	futureReq, err := http.NewRequest("POST", "/deploy", bytes.NewReader(body))
	assert.Nil(t, err, "")
	futureReq.Header.Add("date", futureDate)
	err = signer.SignRequest(privkey, "default", futureReq, body)
	assert.Nil(t, err, "")
	err = signature.HTTPSignatureHandler(futureReq, ts)
	assert.NotNil(t, err, "")
	assert.Equal(t, "date header is expired or out of bounds", err.Error(), "")

	// 8. Request with Date header not in signed headers
	signature.ResetReplayCache()
	signerWithoutDate := assertSignerWithHeaders(t, []string{httpsig.RequestTarget, "digest"})
	noDateSignReq, err := http.NewRequest("POST", "/deploy", bytes.NewReader(body))
	assert.Nil(t, err, "")
	noDateSignReq.Header.Add("date", time.Now().UTC().Format(http.TimeFormat))
	err = signerWithoutDate.SignRequest(privkey, "default", noDateSignReq, body)
	assert.Nil(t, err, "")
	err = signature.HTTPSignatureHandler(noDateSignReq, ts)
	assert.NotNil(t, err, "")
	assert.Equal(t, "date header must be signed", err.Error(), "")
}
