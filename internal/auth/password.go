package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	MinPasswordLength = 10
	MaxPasswordLength = 1024
)

// Argon2Params controls Argon2id work factors.
type Argon2Params struct {
	MemoryKiB uint32
	Time      uint32
	Threads   uint8
	SaltLen   uint32
	KeyLen    uint32
}

// DefaultArgon2Params matches OWASP-recommended interactive Argon2id settings.
var DefaultArgon2Params = Argon2Params{
	MemoryKiB: 64 * 1024,
	Time:      3,
	Threads:   2,
	SaltLen:   16,
	KeyLen:    32,
}

// FastTestArgon2Params reduces work factor for fast unit and integration tests.
var FastTestArgon2Params = Argon2Params{
	MemoryKiB: 8 * 1024,
	Time:      1,
	Threads:   1,
	SaltLen:   16,
	KeyLen:    32,
}

// HashPassword hashes password using Argon2id and encodes it in PHC string format.
func HashPassword(password string, params Argon2Params) (string, error) {
	if len(password) < MinPasswordLength {
		return "", fmt.Errorf("password must be at least %d characters", MinPasswordLength)
	}
	if len(password) > MaxPasswordLength {
		return "", fmt.Errorf("password must be at most %d characters", MaxPasswordLength)
	}
	salt := make([]byte, params.SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, params.Time, params.MemoryKiB, params.Threads, params.KeyLen)
	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		params.MemoryKiB,
		params.Time,
		params.Threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// VerifyPassword compares password against a PHC-encoded Argon2id hash in constant time.
func VerifyPassword(password, encoded string) (bool, error) {
	if len(password) > MaxPasswordLength {
		return false, nil
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, errors.New("invalid argon2id hash format")
	}
	if !strings.HasPrefix(parts[2], "v=") {
		return false, errors.New("missing argon2id version")
	}
	ver, err := strconv.Atoi(strings.TrimPrefix(parts[2], "v="))
	if err != nil || ver != argon2.Version {
		return false, errors.New("unsupported argon2id version")
	}

	var memory uint64
	var timeCost uint64
	var threads uint64
	for _, kv := range strings.Split(parts[3], ",") {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			return false, errors.New("invalid argon2id parameter segment")
		}
		parsed, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			return false, fmt.Errorf("invalid argon2id parameter %q", k)
		}
		switch k {
		case "m":
			memory = parsed
		case "t":
			timeCost = parsed
		case "p":
			threads = parsed
		default:
			return false, fmt.Errorf("unknown argon2id parameter %q", k)
		}
	}
	if memory == 0 || timeCost == 0 || threads == 0 || threads > 255 {
		return false, errors.New("invalid argon2id work factor")
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, errors.New("invalid argon2id salt encoding")
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expected) == 0 {
		return false, errors.New("invalid argon2id digest encoding")
	}

	actual := argon2.IDKey([]byte(password), salt, uint32(timeCost), uint32(memory), uint8(threads), uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}
