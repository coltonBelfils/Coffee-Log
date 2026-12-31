package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

var (
	// ErrBlobNotFound is returned when a requested blob key does not exist.
	ErrBlobNotFound = errors.New("blob not found")
	// ErrInvalidKey is returned when a blob key fails safety validation.
	ErrInvalidKey = errors.New("invalid blob key")
	// ErrUnsupportedMediaType is returned for unsupported image MIME types.
	ErrUnsupportedMediaType = errors.New("unsupported image media type")
	// ErrImageTooLarge is returned when an upload exceeds allowed byte or pixel bounds.
	ErrImageTooLarge = errors.New("image exceeds maximum allowed size")
	// ErrInvalidImage is returned when image bytes cannot be decoded.
	ErrInvalidImage = errors.New("invalid image data")
)

// BlobStore abstracts binary object storage so local disk can be swapped for S3/R2 later.
type BlobStore interface {
	Put(ctx context.Context, key string, r io.Reader) (int64, error)
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)
}

// ValidateKey ensures a blob key is a safe, relative, forward-slash path with no traversal.
func ValidateKey(key string) error {
	if key == "" || strings.HasPrefix(key, "/") || strings.HasSuffix(key, "/") {
		return fmt.Errorf("%w: %q", ErrInvalidKey, key)
	}
	if strings.ContainsRune(key, '\\') || strings.ContainsRune(key, 0) {
		return fmt.Errorf("%w: %q", ErrInvalidKey, key)
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		ok := (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '/' || c == '_' || c == '.' || c == '-'
		if !ok {
			return fmt.Errorf("%w: disallowed character in %q", ErrInvalidKey, key)
		}
	}
	for _, seg := range strings.Split(key, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("%w: invalid path segment in %q", ErrInvalidKey, key)
		}
	}
	return nil
}
