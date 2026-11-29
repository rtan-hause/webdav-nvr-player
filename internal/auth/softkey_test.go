package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"
)

// softKey is a software passkey (an ES256 platform authenticator that
// always verifies the user) for driving the WebAuthn endpoints in tests.
type softKey struct {
	t      *testing.T
	origin string
	id     []byte
	key    *ecdsa.PrivateKey
	count  uint32
}

func newSoftKey(t *testing.T, origin string) *softKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, 16)
	rand.Read(id)
	return &softKey{t: t, origin: origin, id: id, key: key}
}

var b64 = base64.RawURLEncoding

// options reads the challenge and RP ID out of a begin response.
func (k *softKey) options(body string) (challenge, rpID string) {
	k.t.Helper()
	var o struct {
		PublicKey struct {
			Challenge string `json:"challenge"`
			RP        struct {
				ID string `json:"id"`
			} `json:"rp"`
			RPID string `json:"rpId"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal([]byte(body), &o); err != nil || o.PublicKey.Challenge == "" {
		k.t.Fatalf("WebAuthn options %q: %v", body, err)
	}
	rpID = o.PublicKey.RP.ID
	if rpID == "" {
		rpID = o.PublicKey.RPID
	}
	return o.PublicKey.Challenge, rpID
}

func (k *softKey) clientData(kind, challenge string) []byte {
	b, _ := json.Marshal(map[string]any{"type": kind, "challenge": challenge, "origin": k.origin, "crossOrigin": false})
	return b
}

func (k *softKey) authData(rpID string, flags protocol.AuthenticatorFlags, attested []byte) []byte {
	h := sha256.Sum256([]byte(rpID))
	d := append(h[:], byte(flags))
	d = binary.BigEndian.AppendUint32(d, k.count)
	return append(d, attested...)
}

// create answers a /api/passkeys/begin response, like navigator.credentials.create.
func (k *softKey) create(beginBody string) json.RawMessage {
	k.t.Helper()
	challenge, rpID := k.options(beginBody)
	pub, err := webauthncbor.Marshal(map[int64]any{
		1: int64(webauthncose.EllipticKey), 3: int64(webauthncose.AlgES256), -1: int64(webauthncose.P256),
		-2: k.key.X.FillBytes(make([]byte, 32)), -3: k.key.Y.FillBytes(make([]byte, 32)),
	})
	if err != nil {
		k.t.Fatal(err)
	}
	attested := make([]byte, 16) // AAGUID: none
	attested = binary.BigEndian.AppendUint16(attested, uint16(len(k.id)))
	attested = append(append(attested, k.id...), pub...)
	auth := k.authData(rpID, protocol.FlagUserPresent|protocol.FlagUserVerified|protocol.FlagAttestedCredentialData, attested)
	obj, err := webauthncbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": auth})
	if err != nil {
		k.t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]any{
		"id": b64.EncodeToString(k.id), "rawId": b64.EncodeToString(k.id), "type": "public-key",
		"response": map[string]any{
			"attestationObject": b64.EncodeToString(obj),
			"clientDataJSON":    b64.EncodeToString(k.clientData("webauthn.create", challenge)),
			"transports":        []string{"internal"},
		},
	})
	return b
}

// get answers a /api/unlock/begin response, like navigator.credentials.get.
// verified false leaves out the user verification flag (no fingerprint).
func (k *softKey) get(beginBody string, verified bool) json.RawMessage {
	k.t.Helper()
	challenge, rpID := k.options(beginBody)
	k.count++
	flags := protocol.FlagUserPresent
	if verified {
		flags |= protocol.FlagUserVerified
	}
	auth := k.authData(rpID, flags, nil)
	cd := k.clientData("webauthn.get", challenge)
	cdh := sha256.Sum256(cd)
	digest := sha256.Sum256(append(append([]byte{}, auth...), cdh[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, k.key, digest[:])
	if err != nil {
		k.t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]any{
		"id": b64.EncodeToString(k.id), "rawId": b64.EncodeToString(k.id), "type": "public-key",
		"response": map[string]any{
			"authenticatorData": b64.EncodeToString(auth),
			"clientDataJSON":    b64.EncodeToString(cd),
			"signature":         b64.EncodeToString(sig),
		},
	})
	return b
}
