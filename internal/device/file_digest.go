package device

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	// maxChatTemplateDigestBytes caps bounded hashing of operator chat-template files.
	maxChatTemplateDigestBytes int64 = 1 << 20 // 1 MiB
	// defaultMaxDraftDigestBytes is the default bounded read limit for draft
	// artifact digest binding when callers do not supply an explicit cap.
	defaultMaxDraftDigestBytes int64 = 64 << 20 // 64 MiB
)

// BoundFileDigest binds a local draft-model or chat-template file by content
// SHA-256 and byte length without storing the local path or raw file contents (#148).
type BoundFileDigest struct {
	Role       string `json:"role"` // "chat_template" | "draft_model"
	SHA256     string `json:"sha256"`
	ByteLength int64  `json:"byte_length"`
}

// SpeculativePairBinding binds a target artifact digest together with its
// draft model file digest and speculative decoding mode (#148). Changing
// either target or draft produces a distinct PairDigest.
type SpeculativePairBinding struct {
	SpecType             string          `json:"spec_type"`
	TargetArtifactDigest string          `json:"target_artifact_digest"`
	Draft                BoundFileDigest `json:"draft"`
	PairDigest           string          `json:"pair_digest"`
}

// BindTemplateFileDigest computes a bounded SHA-256 digest over a regular,
// non-symlink chat template file. Neither the path nor raw template content is
// returned in the resulting descriptor.
func BindTemplateFileDigest(path string) (BoundFileDigest, error) {
	return bindBoundedRegularFileDigest("chat_template", path, maxChatTemplateDigestBytes)
}

// BindDraftFileDigest computes a bounded streaming SHA-256 digest over a
// regular, non-symlink draft model file up to maxBytes (defaults to 64 MiB if
// maxBytes <= 0). Symlinks, non-regular files, empty files, and files above
// the cap are refused cleanly so partial reads are never labeled whole-file SHA-256.
func BindDraftFileDigest(path string, maxBytes int64) (BoundFileDigest, error) {
	if maxBytes <= 0 {
		maxBytes = defaultMaxDraftDigestBytes
	}
	return bindBoundedRegularFileDigest("draft_model", path, maxBytes)
}

// BindSpeculativePair seals a speculative decoding pair from target artifact
// digest, draft file path, and declared spec_type without storing paths or
// raw file contents (#148).
func BindSpeculativePair(targetArtifactDigest, draftPath, specType string, maxDraftBytes int64) (SpeculativePairBinding, error) {
	target := strings.TrimSpace(targetArtifactDigest)
	if target == "" {
		return SpeculativePairBinding{}, errors.New("target artifact digest is required")
	}
	mode := strings.TrimSpace(specType)
	if mode == "" {
		return SpeculativePairBinding{}, errors.New("spec_type is required")
	}
	draft, err := BindDraftFileDigest(draftPath, maxDraftBytes)
	if err != nil {
		return SpeculativePairBinding{}, err
	}
	return SpeculativePairBinding{
		SpecType:             mode,
		TargetArtifactDigest: target,
		Draft:                draft,
		PairDigest:           SpeculativePairDigest(mode, target, draft.SHA256, draft.ByteLength),
	}, nil
}

// SpeculativePairDigest replays a pair commitment without reopening a local file.
func SpeculativePairDigest(mode, target, draftSHA string, bytes int64) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "fitr.speculative-pair.v1\x00%s\x00%s\x00%s\x00%d",
		mode, target, draftSHA, bytes)
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

func bindBoundedRegularFileDigest(role, path string, limit int64) (BoundFileDigest, error) {
	if strings.TrimSpace(path) == "" {
		return BoundFileDigest{}, fmt.Errorf("%s path is required", role)
	}
	info, err := os.Lstat(path)
	if err != nil {
		return BoundFileDigest{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return BoundFileDigest{}, fmt.Errorf("%s path must not be a symlink", role)
	}
	if !info.Mode().IsRegular() {
		return BoundFileDigest{}, fmt.Errorf("%s path must be a regular file", role)
	}
	if info.Size() > limit {
		return BoundFileDigest{}, fmt.Errorf("%s file exceeds bounded digest cap (%d bytes)", role, limit)
	}
	f, err := os.Open(path)
	if err != nil {
		return BoundFileDigest{}, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) || !opened.Mode().IsRegular() {
		return BoundFileDigest{}, errors.New("file replaced before hashing")
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, limit+1))
	if err != nil {
		return BoundFileDigest{}, err
	}
	if n == 0 {
		return BoundFileDigest{}, fmt.Errorf("%s file is empty", role)
	}
	if n > limit {
		return BoundFileDigest{}, fmt.Errorf("%s file exceeds bounded digest cap (%d bytes)", role, limit)
	}
	after, err := os.Lstat(path)
	if err != nil || !os.SameFile(info, after) || n != info.Size() || after.Size() != n || !after.ModTime().Equal(info.ModTime()) {
		return BoundFileDigest{}, errors.New("file changed while hashing")
	}
	return BoundFileDigest{
		Role:       role,
		SHA256:     "sha256:" + hex.EncodeToString(h.Sum(nil)),
		ByteLength: n,
	}, nil
}
