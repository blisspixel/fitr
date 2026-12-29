package calibration

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/blisspixel/fitr/internal/strictjson"
)

const (
	// TrustReceiptSchemaV2 is the versioned post-quantum / hybrid calibration
	// evidence trust receipt schema. Legacy v1 Ed25519 receipts continue using
	// TrustReceiptSchema ("fitr.calibration.trust.ed25519.v1") and remain
	// readable with an explicit legacy trust label.
	TrustReceiptSchemaV2 = "fitr.calibration.trust.v2"

	// TrustPolicySchemaV2 identifies an external calibration evidence trust
	// policy bundle. It is purpose-separated from release-signing trust bundles
	// (fitr.release.trust-bundle.v1).
	TrustPolicySchemaV2 = "fitr.calibration.trust-policy.v2"

	// TrustRootPurpose binds every v2 calibration trust key and receipt to
	// calibration evidence verification, preventing cross-protocol reuse.
	TrustRootPurpose = "fitr.calibration.evidence.trust.v2"

	TrustProfileLegacyEd25519 = "legacy-ed25519"
	TrustProfileHybridPQ      = "ed25519+mldsa-87"
	TrustProfileMLDSA87       = "mldsa-87"

	TrustMinProfileLegacy   = "legacy-ed25519"
	TrustMinProfilePQ       = "pq"
	TrustMinProfileHybridPQ = "ed25519+mldsa-87"
	TrustMinProfileMLDSA87  = "mldsa-87"

	TrustDigestSHA512 = "sha512"
	TrustDigestSHA384 = "sha384"

	TrustKeyStatusActive     = "active"
	TrustKeyStatusNext       = "next"
	TrustKeyStatusDeprecated = "deprecated"
	TrustKeyStatusRevoked    = "revoked"

	// MLDSA87PublicKeyBytes and MLDSA87SignatureBytes are the FIPS 204 ML-DSA-87 sizes.
	MLDSA87PublicKeyBytes = 2592
	MLDSA87SignatureBytes = 4627

	trustV2PayloadDomain = "fitr.calibration.trust.v2\x00"
	trustV2MLDSAContext  = "fitr.calibration.evidence.v2"
	trustV2KeyIDDomain   = "fitr.calibration.key-id.v2\x00"

	maxTrustPolicyBytes = 512 << 10
	maxTrustPolicyKeys  = 64
	maxTrustIssuerBytes = 128
)

// TrustReceiptSignature carries the detached cryptographic signatures for a
// version 2 calibration evidence trust receipt. Public keys are resolved from
// an external TrustPolicy rather than trusted from the report itself.
type TrustReceiptSignature struct {
	Ed25519 string `json:"ed25519,omitempty"`
	MLDSA87 string `json:"mldsa87,omitempty"`
}

// TrustIssuerKey represents one pinned calibration-evidence signing key inside
// an external TrustPolicy. It is strictly purpose-separated from release
// signing (#155).
type TrustIssuerKey struct {
	Issuer        string `json:"issuer"`
	KeyID         string `json:"key_id"`
	Purpose       string `json:"purpose"`
	Algorithm     string `json:"algorithm"`
	Status        string `json:"status"`
	NotBefore     string `json:"not_before"`
	NotAfter      string `json:"not_after"`
	Ed25519PubB64 string `json:"ed25519_public_key,omitempty"`
	MLDSA87PubB64 string `json:"mldsa87_public_key"`
}

// TrustVerification reports the outcome of verifying a calibration report's
// trust receipt against an external TrustPolicy. Legacy classical receipts
// carry Legacy=true and Profile="legacy-ed25519", clearly distinct from v2
// post-quantum profiles.
type TrustVerification struct {
	Verified      bool   `json:"verified"`
	Schema        string `json:"schema,omitempty"`
	Profile       string `json:"profile,omitempty"`
	Legacy        bool   `json:"legacy,omitempty"`
	PostQuantum   bool   `json:"post_quantum,omitempty"`
	Issuer        string `json:"issuer,omitempty"`
	KeyID         string `json:"key_id,omitempty"`
	KeyStatus     string `json:"key_status,omitempty"`
	PayloadDigest string `json:"payload_digest,omitempty"`
	Reason        string `json:"reason,omitempty"`
}

// TrustSignerV2 holds issuer metadata and private keys for signing a version 2
// calibration evidence report. Private keys are never embedded in reports.
type TrustSignerV2 struct {
	Issuer    string
	Algorithm string
	DigestAlg string
	Ed25519   ed25519.PrivateKey
	MLDSA87   *mldsa.PrivateKey
}

type trustV2SignedEnvelope struct {
	Schema        string `json:"schema"`
	Purpose       string `json:"purpose"`
	Algorithm     string `json:"algorithm"`
	Issuer        string `json:"issuer"`
	KeyID         string `json:"key_id"`
	SignedAt      string `json:"signed_at"`
	PayloadDigest string `json:"payload_digest"`
}

type parsedTrustKey struct {
	issuer    string
	algorithm string
	status    string
	notBefore time.Time
	notAfter  time.Time
	edPub     ed25519.PublicKey
	pqPub     *mldsa.PublicKey
}

// NewTrustSignerHybridV2 generates a fresh dual Ed25519 + ML-DSA-87 signer
// scoped to calibration evidence verification.
func NewTrustSignerHybridV2(issuer string) (TrustSignerV2, error) {
	cleanIssuer, err := validateTrustIssuerName(issuer)
	if err != nil {
		return TrustSignerV2{}, err
	}
	_, edPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return TrustSignerV2{}, fmt.Errorf("generate ed25519 calibration key: %w", err)
	}
	pqPriv, err := mldsa.GenerateKey(mldsa.MLDSA87())
	if err != nil {
		return TrustSignerV2{}, fmt.Errorf("generate mldsa-87 calibration key: %w", err)
	}
	return TrustSignerV2{
		Issuer:    cleanIssuer,
		Algorithm: TrustProfileHybridPQ,
		DigestAlg: TrustDigestSHA512,
		Ed25519:   edPriv,
		MLDSA87:   pqPriv,
	}, nil
}

// NewTrustSignerMLDSA87V2 generates a fresh pure ML-DSA-87 signer scoped to
// calibration evidence verification.
func NewTrustSignerMLDSA87V2(issuer string) (TrustSignerV2, error) {
	cleanIssuer, err := validateTrustIssuerName(issuer)
	if err != nil {
		return TrustSignerV2{}, err
	}
	pqPriv, err := mldsa.GenerateKey(mldsa.MLDSA87())
	if err != nil {
		return TrustSignerV2{}, fmt.Errorf("generate mldsa-87 calibration key: %w", err)
	}
	return TrustSignerV2{
		Issuer:    cleanIssuer,
		Algorithm: TrustProfileMLDSA87,
		DigestAlg: TrustDigestSHA512,
		MLDSA87:   pqPriv,
	}, nil
}

// ComputeTrustKeyIDV2 computes the canonical SHA-512 content-addressed key
// identifier binding purpose, issuer, algorithm, and public key material.
func ComputeTrustKeyIDV2(issuer, algorithm string, edPub ed25519.PublicKey, pqPub *mldsa.PublicKey) (string, error) {
	cleanIssuer, err := validateTrustIssuerName(issuer)
	if err != nil {
		return "", err
	}
	if !validTrustAlgorithmV2(algorithm) {
		return "", fmt.Errorf("unsupported calibration v2 trust algorithm %q", algorithm)
	}
	if pqPub == nil || pqPub.Parameters() != mldsa.MLDSA87() {
		return "", errors.New("ML-DSA-87 public key is required")
	}
	pqBytes := pqPub.Bytes()
	if len(pqBytes) != MLDSA87PublicKeyBytes {
		return "", errors.New("invalid ML-DSA-87 public key size")
	}
	if algorithm == TrustProfileHybridPQ && len(edPub) != ed25519.PublicKeySize {
		return "", errors.New("ed25519+mldsa-87 requires a 32-byte Ed25519 public key")
	}
	if algorithm == TrustProfileMLDSA87 && len(edPub) != 0 {
		return "", errors.New("mldsa-87 key must not carry an Ed25519 public key")
	}
	h := sha512.New()
	h.Write([]byte(trustV2KeyIDDomain))
	h.Write([]byte(TrustRootPurpose))
	h.Write([]byte{0})
	h.Write([]byte(cleanIssuer))
	h.Write([]byte{0})
	h.Write([]byte(algorithm))
	h.Write([]byte{0})
	h.Write(edPub)
	h.Write([]byte{0})
	h.Write(pqBytes)
	return "sha512:" + hex.EncodeToString(h.Sum(nil)), nil
}

// PublicKeySlot exports the signer's public key material as a TrustIssuerKey
// entry suitable for inclusion in an external TrustPolicy bundle.
func (s TrustSignerV2) PublicKeySlot(status string, notBefore, notAfter time.Time) (TrustIssuerKey, error) {
	cleanIssuer, err := validateTrustIssuerName(s.Issuer)
	if err != nil {
		return TrustIssuerKey{}, err
	}
	if !validTrustKeyStatus(status) {
		return TrustIssuerKey{}, fmt.Errorf("unsupported calibration trust key status %q", status)
	}
	if notBefore.IsZero() || notAfter.IsZero() || !notAfter.After(notBefore) {
		return TrustIssuerKey{}, errors.New("invalid calibration trust key validity window")
	}
	edPub, pqPub, err := s.publicKeys()
	if err != nil {
		return TrustIssuerKey{}, err
	}
	keyID, err := ComputeTrustKeyIDV2(cleanIssuer, s.Algorithm, edPub, pqPub)
	if err != nil {
		return TrustIssuerKey{}, err
	}
	slot := TrustIssuerKey{
		Issuer:        cleanIssuer,
		KeyID:         keyID,
		Purpose:       TrustRootPurpose,
		Algorithm:     s.Algorithm,
		Status:        status,
		NotBefore:     notBefore.UTC().Format(time.RFC3339),
		NotAfter:      notAfter.UTC().Format(time.RFC3339),
		MLDSA87PubB64: base64.RawStdEncoding.EncodeToString(pqPub.Bytes()),
	}
	if len(edPub) == ed25519.PublicKeySize {
		slot.Ed25519PubB64 = base64.RawStdEncoding.EncodeToString(edPub)
	}
	return slot, nil
}

func (s TrustSignerV2) publicKeys() (ed25519.PublicKey, *mldsa.PublicKey, error) {
	if !validTrustAlgorithmV2(s.Algorithm) {
		return nil, nil, fmt.Errorf("unsupported calibration v2 trust algorithm %q", s.Algorithm)
	}
	if s.MLDSA87 == nil || s.MLDSA87.PublicKey().Parameters() != mldsa.MLDSA87() {
		return nil, nil, errors.New("ML-DSA-87 private key is required")
	}
	pqPub := s.MLDSA87.PublicKey()
	if s.Algorithm == TrustProfileMLDSA87 {
		if len(s.Ed25519) != 0 {
			return nil, nil, errors.New("mldsa-87 signer must not carry an Ed25519 private key")
		}
		return nil, pqPub, nil
	}
	if len(s.Ed25519) != ed25519.PrivateKeySize {
		return nil, nil, errors.New("ed25519+mldsa-87 signer requires a valid Ed25519 private key")
	}
	edPub, ok := s.Ed25519.Public().(ed25519.PublicKey)
	if !ok || len(edPub) != ed25519.PublicKeySize {
		return nil, nil, errors.New("signing key does not carry an Ed25519 public key")
	}
	return edPub, pqPub, nil
}

// SignPairV2 normalizes and validates a calibration report and attaches a
// version 2 post-quantum or hybrid trust receipt. It refuses to overwrite an
// existing trust receipt: re-signing a historical report today does not prove
// prior authenticity or underlying calibration accuracy.
func SignPairV2(r *PairReport, signer TrustSignerV2, signedAt time.Time) error {
	if r == nil {
		return errors.New("cannot sign a nil calibration report")
	}
	if r.Trust != nil {
		return errors.New("calibration report already carries a trust receipt; automatic re-signing is refused because signing today does not prove prior authenticity or calibration accuracy")
	}
	if signedAt.IsZero() {
		return errors.New("signing timestamp is required")
	}
	cleanIssuer, err := validateTrustIssuerName(signer.Issuer)
	if err != nil {
		return err
	}
	edPub, pqPub, err := signer.publicKeys()
	if err != nil {
		return err
	}
	keyID, err := ComputeTrustKeyIDV2(cleanIssuer, signer.Algorithm, edPub, pqPub)
	if err != nil {
		return err
	}
	digestAlg := signer.DigestAlg
	if digestAlg == "" {
		digestAlg = TrustDigestSHA512
	}
	r.Schema = PairSchema
	*r = normalizePair(*r)
	if err := validatePair(*r); err != nil {
		return err
	}
	payload, err := trustPayload(*r)
	if err != nil {
		return err
	}
	digest, err := payloadDigestV2(digestAlg, payload)
	if err != nil {
		return err
	}
	receipt := TrustReceipt{
		Schema:        TrustReceiptSchemaV2,
		Purpose:       TrustRootPurpose,
		Algorithm:     signer.Algorithm,
		Issuer:        cleanIssuer,
		KeyID:         keyID,
		SignedAt:      signedAt.UTC().Format(time.RFC3339),
		PayloadDigest: digest,
	}
	sigs, err := signReceiptV2(signer, receipt)
	if err != nil {
		return err
	}
	receipt.Signatures = sigs
	r.Trust = &receipt
	return nil
}

func signReceiptV2(signer TrustSignerV2, receipt TrustReceipt) (*TrustReceiptSignature, error) {
	signingMsg, err := trustV2SigningMessage(receipt)
	if err != nil {
		return nil, err
	}
	pqSig, err := signer.MLDSA87.SignDeterministic(signingMsg, &mldsa.Options{Context: trustV2MLDSAContext})
	if err != nil {
		return nil, fmt.Errorf("sign calibration ML-DSA-87: %w", err)
	}
	sigs := &TrustReceiptSignature{
		MLDSA87: base64.RawStdEncoding.EncodeToString(pqSig),
	}
	if signer.Algorithm == TrustProfileHybridPQ {
		edMsg := ed25519V2SigningMessage(signingMsg)
		sigs.Ed25519 = base64.RawStdEncoding.EncodeToString(ed25519.Sign(signer.Ed25519, edMsg))
	}
	return sigs, nil
}

// DecodeTrustPolicy strictly parses and validates a version 2 external
// calibration evidence trust policy bundle, failing closed on unknown fields,
// wrong purpose, release-signing schemas, forged key IDs, or invalid keys.
func DecodeTrustPolicy(raw []byte) (TrustPolicy, error) {
	if len(raw) == 0 || len(raw) > maxTrustPolicyBytes {
		return TrustPolicy{}, errors.New("calibration trust policy size is out of bounds")
	}
	var policy TrustPolicy
	if err := strictjson.UnmarshalExact(raw, &policy); err != nil {
		return TrustPolicy{}, fmt.Errorf("decode calibration trust policy: %w", err)
	}
	if policy.Schema != TrustPolicySchemaV2 || policy.Version < 1 {
		return TrustPolicy{}, errors.New("unsupported calibration trust policy schema or version")
	}
	if policy.Purpose != TrustRootPurpose {
		return TrustPolicy{}, fmt.Errorf("unexpected calibration trust policy purpose %q", policy.Purpose)
	}
	if policy.MinProfile == "" {
		return TrustPolicy{}, errors.New("calibration trust policy must declare min_profile")
	}
	if err := policy.Validate(); err != nil {
		return TrustPolicy{}, err
	}
	if len(policy.Keys) == 0 && len(policy.PublicKeys) == 0 {
		return TrustPolicy{}, errors.New("calibration trust policy declares no trusted keys")
	}
	return policy, nil
}

// Validate verifies structural, purpose-separation, key-binding, and profile
// invariants on an external calibration trust policy.
func (p TrustPolicy) Validate() error {
	if p.Schema != "" && p.Schema != TrustPolicySchemaV2 {
		return fmt.Errorf("unsupported calibration trust policy schema %q", p.Schema)
	}
	if p.Purpose != "" && p.Purpose != TrustRootPurpose {
		return fmt.Errorf("unexpected calibration trust policy purpose %q", p.Purpose)
	}
	if p.MinProfile != "" && !validTrustMinProfile(p.MinProfile) {
		return fmt.Errorf("unsupported calibration minimum trust profile %q", p.MinProfile)
	}
	if len(p.Keys) > maxTrustPolicyKeys || len(p.PublicKeys) > maxTrustPolicyKeys {
		return errors.New("calibration trust policy key count exceeds limit")
	}
	for _, issuer := range p.AllowedIssuers {
		clean, err := validateTrustIssuerName(issuer)
		if err != nil || clean != issuer {
			return fmt.Errorf("invalid allowed issuer %q", issuer)
		}
	}
	seen := make(map[string]bool, len(p.Keys))
	for i, slot := range p.Keys {
		if _, err := parseTrustIssuerKey(slot); err != nil {
			return fmt.Errorf("calibration trust key %d: %w", i+1, err)
		}
		if seen[slot.KeyID] {
			return fmt.Errorf("duplicate calibration trust key_id %q", slot.KeyID)
		}
		seen[slot.KeyID] = true
	}
	for i, raw := range p.PublicKeys {
		decoded, err := base64.RawStdEncoding.DecodeString(raw)
		if err != nil || len(decoded) != ed25519.PublicKeySize {
			return fmt.Errorf("legacy calibration Ed25519 key %d is invalid", i+1)
		}
	}
	return nil
}

// VerifyPairTrustWithPolicy verifies a calibration pair report's trust receipt
// against an external TrustPolicy at time at, returning an explicit trust
// classification distinguishing legacy Ed25519 from post-quantum v2 profiles.
func VerifyPairTrustWithPolicy(r PairReport, policy TrustPolicy, at time.Time) (TrustVerification, error) {
	return policy.VerifyAt(r, at)
}

// VerifyAt evaluates r's trust receipt against the policy at timestamp at.
func (p TrustPolicy) VerifyAt(r PairReport, at time.Time) (TrustVerification, error) {
	if err := p.Validate(); err != nil {
		return TrustVerification{Reason: err.Error()}, err
	}
	if r.Trust == nil {
		err := errors.New("calibration report is unsigned")
		return TrustVerification{Reason: err.Error()}, err
	}
	receipt := *r.Trust
	switch receipt.Schema {
	case TrustReceiptSchema:
		return p.verifyLegacyV1(r, receipt)
	case TrustReceiptSchemaV2:
		return p.verifyV2(r, receipt, at)
	default:
		err := fmt.Errorf("unsupported calibration trust schema %q", receipt.Schema)
		return TrustVerification{Schema: receipt.Schema, Reason: err.Error()}, err
	}
}

func (p TrustPolicy) evaluationTime() time.Time {
	if !p.Now.IsZero() {
		return p.Now.UTC()
	}
	return time.Now().UTC()
}

func (p TrustPolicy) effectiveMinProfile() string {
	if p.MinProfile != "" {
		return p.MinProfile
	}
	if len(p.Keys) > 0 && len(p.PublicKeys) == 0 {
		return TrustMinProfilePQ
	}
	return TrustMinProfileLegacy
}

func (p TrustPolicy) verifyLegacyV1(r PairReport, receipt TrustReceipt) (TrustVerification, error) {
	out := TrustVerification{
		Schema:        TrustReceiptSchema,
		Profile:       TrustProfileLegacyEd25519,
		Legacy:        true,
		PostQuantum:   false,
		PayloadDigest: receipt.PayloadSHA256,
	}
	minProfile := p.effectiveMinProfile()
	if !policyAllowsProfile(minProfile, TrustProfileLegacyEd25519) {
		err := fmt.Errorf("calibration trust policy requires %q, rejecting %s", minProfile, TrustProfileLegacyEd25519)
		out.Reason = err.Error()
		return out, err
	}
	if err := verifyLegacyPairTrustV1(r, receipt); err != nil {
		out.Reason = err.Error()
		return out, err
	}
	if !slices.Contains(p.PublicKeys, receipt.PublicKey) {
		err := errors.New("calibration signer is not in the external trust policy")
		out.Reason = err.Error()
		return out, err
	}
	out.Verified = true
	return out, nil
}

func (p TrustPolicy) verifyV2(r PairReport, receipt TrustReceipt, at time.Time) (TrustVerification, error) {
	out := TrustVerification{
		Schema:        TrustReceiptSchemaV2,
		Profile:       receipt.Algorithm,
		Issuer:        receipt.Issuer,
		KeyID:         receipt.KeyID,
		PayloadDigest: receipt.PayloadDigest,
	}
	if err := validateReceiptV2Envelope(receipt, at); err != nil {
		out.Reason = err.Error()
		return out, err
	}
	out.PostQuantum = true
	minProfile := p.effectiveMinProfile()
	if !policyAllowsProfile(minProfile, receipt.Algorithm) {
		err := fmt.Errorf("calibration trust policy requires %q, rejecting %q", minProfile, receipt.Algorithm)
		out.Reason = err.Error()
		return out, err
	}
	if !policyAllowsIssuer(p.AllowedIssuers, receipt.Issuer) {
		err := fmt.Errorf("calibration issuer %q is not allowed by trust policy", receipt.Issuer)
		out.Reason = err.Error()
		return out, err
	}
	key, err := p.resolveV2Key(receipt, at)
	if err != nil {
		out.Reason = err.Error()
		return out, err
	}
	r.Trust = nil
	payload, err := trustPayload(normalizePair(r))
	if err != nil {
		out.Reason = err.Error()
		return out, err
	}
	if err := verifyPayloadDigestV2(receipt.PayloadDigest, payload); err != nil {
		out.Reason = err.Error()
		return out, err
	}
	signingMsg, err := trustV2SigningMessage(receipt)
	if err != nil {
		out.Reason = err.Error()
		return out, err
	}
	if err := verifyReceiptV2Signatures(receipt, key, signingMsg); err != nil {
		out.Reason = err.Error()
		return out, err
	}
	out.Verified = true
	out.KeyStatus = key.status
	return out, nil
}

func validateReceiptV2Envelope(receipt TrustReceipt, at time.Time) error {
	if at.IsZero() {
		return errors.New("verification timestamp is required")
	}
	if receipt.PublicKey != "" || receipt.PayloadSHA256 != "" || receipt.Signature != "" {
		return errors.New("v2 calibration trust receipt must not carry legacy v1 fields")
	}
	if receipt.Purpose != TrustRootPurpose {
		return fmt.Errorf("unexpected calibration trust receipt purpose %q", receipt.Purpose)
	}
	if !validTrustAlgorithmV2(receipt.Algorithm) {
		return fmt.Errorf("unsupported calibration trust algorithm %q", receipt.Algorithm)
	}
	if _, err := validateTrustIssuerName(receipt.Issuer); err != nil {
		return err
	}
	if receipt.KeyID == "" {
		return errors.New("calibration trust receipt is missing key_id")
	}
	if receipt.Signatures == nil {
		return errors.New("calibration trust receipt is missing signatures")
	}
	return nil
}

func (p TrustPolicy) resolveV2Key(receipt TrustReceipt, at time.Time) (parsedTrustKey, error) {
	signedAt, err := time.Parse(time.RFC3339, receipt.SignedAt)
	if err != nil {
		return parsedTrustKey{}, fmt.Errorf("invalid calibration trust signed_at: %w", err)
	}
	for _, slot := range p.Keys {
		if slot.KeyID != receipt.KeyID {
			continue
		}
		key, parseErr := parseTrustIssuerKey(slot)
		if parseErr != nil {
			return parsedTrustKey{}, parseErr
		}
		if key.issuer != receipt.Issuer {
			return parsedTrustKey{}, errors.New("calibration trust receipt issuer does not match pinned key")
		}
		if key.algorithm != receipt.Algorithm {
			return parsedTrustKey{}, errors.New("calibration trust receipt algorithm does not match pinned key")
		}
		if key.status == TrustKeyStatusRevoked {
			return parsedTrustKey{}, fmt.Errorf("calibration trust key %s is revoked", slot.KeyID)
		}
		if signedAt.Before(key.notBefore) || signedAt.After(key.notAfter) {
			return parsedTrustKey{}, fmt.Errorf("calibration trust receipt signed_at is outside key %s validity window", slot.KeyID)
		}
		if at.Before(key.notBefore) || at.After(key.notAfter) {
			return parsedTrustKey{}, fmt.Errorf("calibration trust key %s is outside its validity window", slot.KeyID)
		}
		return key, nil
	}
	return parsedTrustKey{}, errors.New("calibration trust key is not in the external trust policy")
}

func parseTrustIssuerKey(slot TrustIssuerKey) (parsedTrustKey, error) {
	if slot.Purpose != TrustRootPurpose {
		return parsedTrustKey{}, fmt.Errorf("unexpected key purpose %q", slot.Purpose)
	}
	cleanIssuer, err := validateTrustIssuerName(slot.Issuer)
	if err != nil || cleanIssuer != slot.Issuer {
		return parsedTrustKey{}, fmt.Errorf("invalid key issuer %q", slot.Issuer)
	}
	if !validTrustAlgorithmV2(slot.Algorithm) {
		return parsedTrustKey{}, fmt.Errorf("unsupported key algorithm %q", slot.Algorithm)
	}
	if !validTrustKeyStatus(slot.Status) {
		return parsedTrustKey{}, fmt.Errorf("unsupported key status %q", slot.Status)
	}
	nb, err := time.Parse(time.RFC3339, slot.NotBefore)
	if err != nil {
		return parsedTrustKey{}, fmt.Errorf("invalid not_before: %w", err)
	}
	na, err := time.Parse(time.RFC3339, slot.NotAfter)
	if err != nil || !na.After(nb) {
		return parsedTrustKey{}, errors.New("invalid or reversed key validity window")
	}
	edPub, pqPub, err := decodeTrustSlotKeys(slot)
	if err != nil {
		return parsedTrustKey{}, err
	}
	wantID, err := ComputeTrustKeyIDV2(cleanIssuer, slot.Algorithm, edPub, pqPub)
	if err != nil || slot.KeyID != wantID {
		return parsedTrustKey{}, errors.New("slot key_id does not match canonical SHA-512 key digest")
	}
	return parsedTrustKey{
		issuer:    cleanIssuer,
		algorithm: slot.Algorithm,
		status:    slot.Status,
		notBefore: nb,
		notAfter:  na,
		edPub:     edPub,
		pqPub:     pqPub,
	}, nil
}

func decodeTrustSlotKeys(slot TrustIssuerKey) (ed25519.PublicKey, *mldsa.PublicKey, error) {
	rawPQ, err := base64.RawStdEncoding.DecodeString(slot.MLDSA87PubB64)
	if err != nil || len(rawPQ) != MLDSA87PublicKeyBytes {
		return nil, nil, errors.New("invalid ML-DSA-87 public key encoding")
	}
	pqPub, err := mldsa.NewPublicKey(mldsa.MLDSA87(), rawPQ)
	if err != nil {
		return nil, nil, fmt.Errorf("parse ML-DSA-87 public key: %w", err)
	}
	if slot.Algorithm == TrustProfileMLDSA87 {
		if slot.Ed25519PubB64 != "" {
			return nil, nil, errors.New("mldsa-87 key slot must not include ed25519_public_key")
		}
		return nil, pqPub, nil
	}
	rawEd, err := base64.RawStdEncoding.DecodeString(slot.Ed25519PubB64)
	if err != nil || len(rawEd) != ed25519.PublicKeySize {
		return nil, nil, errors.New("invalid Ed25519 public key encoding")
	}
	return ed25519.PublicKey(rawEd), pqPub, nil
}

func verifyReceiptV2Signatures(receipt TrustReceipt, key parsedTrustKey, signingMsg []byte) error {
	sigs := receipt.Signatures
	pqSig, err := base64.RawStdEncoding.DecodeString(sigs.MLDSA87)
	if err != nil || len(pqSig) != MLDSA87SignatureBytes {
		return errors.New("missing or malformed ML-DSA-87 signature")
	}
	if err := mldsa.Verify(key.pqPub, signingMsg, pqSig, &mldsa.Options{Context: trustV2MLDSAContext}); err != nil {
		return fmt.Errorf("ML-DSA-87 signature verification failed: %w", err)
	}
	if receipt.Algorithm == TrustProfileMLDSA87 {
		if sigs.Ed25519 != "" {
			return errors.New("mldsa-87 receipt must not carry an Ed25519 signature")
		}
		return nil
	}
	edSig, err := base64.RawStdEncoding.DecodeString(sigs.Ed25519)
	if err != nil || len(edSig) != ed25519.SignatureSize {
		return errors.New("missing or malformed Ed25519 signature")
	}
	if !ed25519.Verify(key.edPub, ed25519V2SigningMessage(signingMsg), edSig) {
		return errors.New("Ed25519 signature verification failed")
	}
	return nil
}

func payloadDigestV2(digestAlg string, payload []byte) (string, error) {
	msg := append([]byte(trustV2PayloadDomain), payload...)
	switch digestAlg {
	case TrustDigestSHA512:
		sum := sha512.Sum512(msg)
		return "sha512:" + hex.EncodeToString(sum[:]), nil
	case TrustDigestSHA384:
		sum := sha512.Sum384(msg)
		return "sha384:" + hex.EncodeToString(sum[:]), nil
	default:
		return "", fmt.Errorf("unsupported calibration v2 payload digest algorithm %q", digestAlg)
	}
}

func verifyPayloadDigestV2(expected string, payload []byte) error {
	alg, _, ok := strings.Cut(expected, ":")
	if !ok {
		return errors.New("calibration v2 payload digest is malformed")
	}
	want, err := payloadDigestV2(alg, payload)
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare([]byte(expected), []byte(want)) != 1 {
		return errors.New("calibration trust digest does not match the report")
	}
	return nil
}

func trustV2SigningMessage(receipt TrustReceipt) ([]byte, error) {
	env := trustV2SignedEnvelope{
		Schema:        receipt.Schema,
		Purpose:       receipt.Purpose,
		Algorithm:     receipt.Algorithm,
		Issuer:        receipt.Issuer,
		KeyID:         receipt.KeyID,
		SignedAt:      receipt.SignedAt,
		PayloadDigest: receipt.PayloadDigest,
	}
	b, err := json.Marshal(env)
	if err != nil {
		return nil, err
	}
	return append([]byte(trustV2PayloadDomain), b...), nil
}

func ed25519V2SigningMessage(signingMsg []byte) []byte {
	out := make([]byte, 0, len(trustV2MLDSAContext)+1+len(signingMsg))
	out = append(out, trustV2MLDSAContext...)
	out = append(out, 0)
	out = append(out, signingMsg...)
	return out
}

func validateTrustIssuerName(issuer string) (string, error) {
	clean := shareableText(issuer)
	if clean == "" || len(clean) > maxTrustIssuerBytes {
		return "", errors.New("calibration trust issuer is empty or exceeds maximum length")
	}
	return clean, nil
}

func validTrustAlgorithmV2(algorithm string) bool {
	return algorithm == TrustProfileHybridPQ || algorithm == TrustProfileMLDSA87
}

func validTrustKeyStatus(status string) bool {
	switch status {
	case TrustKeyStatusActive, TrustKeyStatusNext, TrustKeyStatusDeprecated, TrustKeyStatusRevoked:
		return true
	default:
		return false
	}
}

func validTrustMinProfile(profile string) bool {
	switch profile {
	case TrustMinProfileLegacy, TrustMinProfilePQ, TrustMinProfileHybridPQ, TrustMinProfileMLDSA87:
		return true
	default:
		return false
	}
}

func policyAllowsProfile(minProfile, profile string) bool {
	switch minProfile {
	case TrustMinProfileLegacy:
		return profile == TrustProfileLegacyEd25519 || profile == TrustProfileHybridPQ || profile == TrustProfileMLDSA87
	case TrustMinProfilePQ:
		return profile == TrustProfileHybridPQ || profile == TrustProfileMLDSA87
	case TrustMinProfileHybridPQ:
		return profile == TrustProfileHybridPQ
	case TrustMinProfileMLDSA87:
		return profile == TrustProfileMLDSA87
	default:
		return false
	}
}

func policyAllowsIssuer(allowed []string, issuer string) bool {
	if len(allowed) == 0 {
		return true
	}
	return slices.Contains(allowed, issuer)
}
