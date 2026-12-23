// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// rangeIPSW is an io.ReaderAt over an HTTP URL: the IPSW read in place, by ranges.
// fwprep's local-IPSW path (parseLocalIPSW + AEA segment decryption + APFS extraction)
// only ever touches the blocks of the paths it extracts, so with the slim filter most
// of the 11 GB archive is never fetched: the fetched counter at the end of an install
// says how much actually came over the wire. Each ReadAt is one Range request for
// exactly the bytes asked for — the AEA layer above already caches decrypted segments,
// and an extra block cache here only thrashes under APFS's scattered access pattern.
type rangeIPSW struct {
	url    string
	size   int64
	client *http.Client

	fetched atomic.Int64
}

func openRangeIPSW(url string) (*rangeIPSW, error) {
	client := &http.Client{Timeout: 180 * time.Second}
	size, err := remoteSize(client, url)
	if err != nil {
		return nil, err
	}
	return &rangeIPSW{url: url, size: size, client: client}, nil
}

func remoteSize(client *http.Client, url string) (int64, error) {
	req, err := http.NewRequest(http.MethodHead, url, nil)
	if err != nil {
		return 0, err
	}
	resp, err := client.Do(req)
	if err == nil && resp.StatusCode == http.StatusOK && resp.ContentLength > 0 {
		resp.Body.Close()
		return resp.ContentLength, nil
	}
	if resp != nil {
		resp.Body.Close()
	}
	// Fall back to a one-byte range and its Content-Range total.
	req, err = http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Range", "bytes=0-0")
	resp, err = client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	cr := resp.Header.Get("Content-Range")
	if i := strings.LastIndex(cr, "/"); i >= 0 {
		if n, err := strconv.ParseInt(cr[i+1:], 10, 64); err == nil && n > 0 {
			return n, nil
		}
	}
	if resp.ContentLength > 0 {
		return resp.ContentLength, nil
	}
	return 0, fmt.Errorf("cannot determine IPSW size from %s (status %s)", url, resp.Status)
}

func (r *rangeIPSW) fetchedBytes() int64 { return r.fetched.Load() }

func (r *rangeIPSW) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, fmt.Errorf("negative offset %d", off)
	}
	if off >= r.size {
		return 0, io.EOF
	}
	want := int64(len(p))
	if off+want > r.size {
		want = r.size - off
	}
	var data []byte
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * time.Second)
		}
		req, err := http.NewRequest(http.MethodGet, r.url, nil)
		if err != nil {
			return 0, err
		}
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", off, off+want-1))
		resp, err := r.client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		// Only a true 206 is usable: a 200 answer means the server ignored the Range
		// header (redirects can strip it), and accepting slices of a whole-archive
		// body per request would pull the archive down over and over.
		if resp.StatusCode != http.StatusPartialContent {
			lastErr = fmt.Errorf("range %d-%d: %s (server ignored Range)", off, off+want-1, resp.Status)
			continue
		}
		r.fetched.Add(int64(len(body)))
		if int64(len(body)) != want {
			lastErr = fmt.Errorf("range %d-%d: got %d bytes", off, off+want-1, len(body))
			continue
		}
		data = body
		lastErr = nil
		break
	}
	if lastErr != nil {
		return 0, lastErr
	}
	n := copy(p, data)
	if int64(n) < want {
		return n, io.EOF
	}
	return n, nil
}

var _ io.ReaderAt = (*rangeIPSW)(nil)
