package biolabrun

import (
	"context"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// MaxRangeSize is the largest byte range the API serves in one request.
const MaxRangeSize = 16 << 20

// downloadChunk is a variable so the tests can force several ranges on a
// small file.
var downloadChunk int64 = MaxRangeSize

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

// DownloadFileParams names one file, the generation to pin (from StatFile)
// and an inclusive byte range [Start, End] of at most MaxRangeSize bytes.
type DownloadFileParams struct {
	Area       string
	Path       string
	Generation string
	Start      int64
	End        int64
}

// DownloadFile returns the bytes of one inclusive range of a file, pinned to
// a generation. Needs the read, files:list and files:download scopes. A 412
// means the file changed since StatFile: stat it again.
//
// operationId: downloadFile
func (c *Client) DownloadFile(ctx context.Context, wsID, prjID string, params DownloadFileParams) ([]byte, error) {
	if params.Start < 0 || params.End < params.Start {
		return nil, fmt.Errorf("biolabrun: invalid byte range %d-%d", params.Start, params.End)
	}
	q := url.Values{"area": {params.Area}, "path": {params.Path}, "generation": {params.Generation}}
	h := http.Header{}
	h.Set("Range", "bytes="+strconv.FormatInt(params.Start, 10)+"-"+strconv.FormatInt(params.End, 10))
	r := &request{
		method: http.MethodGet,
		path:   projectPath(wsID, prjID) + "/files/download",
		query:  q,
		header: h,
		// Success is bytes and failure is JSON; asking for JSON only could
		// be refused by a strict server.
		accept: "application/octet-stream, application/json",
	}
	resp, err := c.do(ctx, r)
	if err != nil {
		return nil, err
	}
	if resp.status != http.StatusPartialContent {
		return nil, &DecodeError{Status: resp.status, RequestID: resp.header.Get("X-Request-Id"), Err: fmt.Errorf("expected 206 Partial Content")}
	}
	if cr := resp.header.Get("Content-Range"); cr != "" {
		if first, ok := contentRangeStart(cr); ok && first != params.Start {
			return nil, &DecodeError{Status: resp.status, RequestID: resp.header.Get("X-Request-Id"), Err: fmt.Errorf("asked for bytes from %d, got %q", params.Start, cr)}
		}
	}
	return resp.body, nil
}

func contentRangeStart(cr string) (int64, bool) {
	s, ok := strings.CutPrefix(strings.TrimSpace(cr), "bytes ")
	if !ok {
		return 0, false
	}
	first, _, ok := strings.Cut(s, "-")
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(first, 10, 64)
	return n, err == nil
}

// DownloadTo writes a whole file to w in ranges of at most 16 MiB, every range
// pinned to the generation StatFile gave, and checks the size and CRC32C at
// the end. It returns the stat it downloaded against. On an *IntegrityError
// the bytes already written to w must not be trusted.
func (c *Client) DownloadTo(ctx context.Context, wsID, prjID string, file FileParams, w io.Writer) (*ProjectFile, error) {
	st, err := c.StatFile(ctx, wsID, prjID, file)
	if err != nil {
		return nil, err
	}
	h := crc32.New(castagnoli)
	out := io.MultiWriter(w, h)
	var got int64
	for got < st.Size {
		end := min(got+downloadChunk, st.Size) - 1
		part, err := c.DownloadFile(ctx, wsID, prjID, DownloadFileParams{Area: file.Area, Path: file.Path, Generation: st.Generation, Start: got, End: end})
		if err != nil {
			return st, err
		}
		if len(part) == 0 {
			return st, &IntegrityError{Path: file.Path, Expected: fmt.Sprintf("%d bytes", st.Size), Got: fmt.Sprintf("%d bytes", got)}
		}
		if _, err := out.Write(part); err != nil {
			return st, err
		}
		got += int64(len(part))
	}
	if got != st.Size {
		return st, &IntegrityError{Path: file.Path, Expected: fmt.Sprintf("%d bytes", st.Size), Got: fmt.Sprintf("%d bytes", got)}
	}
	// The API's crc32c is the big-endian checksum in lowercase hexadecimal.
	sum := fmt.Sprintf("%08x", h.Sum32())
	if !strings.EqualFold(sum, st.CRC32C) {
		return st, &IntegrityError{Path: file.Path, Expected: "crc32c " + st.CRC32C, Got: "crc32c " + sum}
	}
	return st, nil
}

// DownloadToFile downloads a whole file to dest like DownloadTo. It writes to
// a temporary file beside dest and renames it only once the CRC32C matches,
// so dest never holds a partial or corrupt file.
func (c *Client) DownloadToFile(ctx context.Context, wsID, prjID string, file FileParams, dest string) (*ProjectFile, error) {
	tmp, err := os.CreateTemp(filepath.Dir(dest), "."+filepath.Base(dest)+".*.part")
	if err != nil {
		return nil, err
	}
	done := false
	defer func() {
		if !done {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	st, err := c.DownloadTo(ctx, wsID, prjID, file, tmp)
	if err != nil {
		return st, err
	}
	if err := tmp.Close(); err != nil {
		return st, err
	}
	if err := os.Rename(tmp.Name(), dest); err != nil {
		return st, err
	}
	done = true
	return st, nil
}
