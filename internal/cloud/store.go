package cloud

import (
	"context"
	"hash/crc64"
	"io"
	"os"
)

type Store interface {
	Put(context.Context, string, string) error
	Verify(context.Context, string, *Receipt) error
	Open(context.Context, string) (io.ReadSeekCloser, error)
}

// Persisted together with Cloud=ready, before any destructive request.
type Receipt struct {
	Size                 int64
	CRC64                uint64
	Source               string
	SourceSize, Modified int64
}

func Fingerprint(ctx context.Context, path string) (*Receipt, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := crc64.New(crc64.MakeTable(crc64.ECMA))
	buf := make([]byte, 256<<10)
	var size int64
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		n, err := f.Read(buf)
		h.Write(buf[:n])
		size += int64(n)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	if size == 0 {
		return nil, io.ErrUnexpectedEOF
	}
	return &Receipt{Size: size, CRC64: h.Sum64()}, nil
}
