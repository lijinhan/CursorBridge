package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
)

// Release CI publishes one SHA-256 per MiB. This index is only a download
// optimization. The assembled archive must still pass the full checksum.
const blockSize = 1 << 20

func assemble(ctx context.Context, info UpdateInfo, base, dest string, report func(DownloadProgress)) error {
	if info.BlocksURL == "" || info.FileSize <= 0 {
		return fmt.Errorf("no block index")
	}
	old, err := os.Open(base)
	if err != nil {
		return err
	}
	defer old.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.BlocksURL, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("block index HTTP %d", res.StatusCode)
	}
	var hashes []string
	if err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&hashes); err != nil {
		return err
	}
	if int64(len(hashes)) != (info.FileSize+blockSize-1)/blockSize {
		return fmt.Errorf("invalid block count")
	}
	offsets := map[string]int64{}
	buf := make([]byte, blockSize)
	for off := int64(0); ; off += blockSize {
		n, e := io.ReadFull(old, buf)
		if n > 0 {
			sum := sha256.Sum256(buf[:n])
			offsets[hex.EncodeToString(sum[:])] = off
		}
		if e == io.EOF || e == io.ErrUnexpectedEOF {
			break
		}
		if e != nil {
			return e
		}
	}
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()
	for i := 0; i < len(hashes); {
		start := int64(i) * blockSize
		off, found := offsets[hashes[i]]
		i++
		if !found {
			for i < len(hashes) {
				if _, ok := offsets[hashes[i]]; ok {
					break
				}
				i++
			}
		}
		end := min(int64(i)*blockSize, info.FileSize)
		if found {
			_, err = io.CopyN(out, io.NewSectionReader(old, off, end-start), end-start)
		} else if start == 0 && end == info.FileSize {
			return fmt.Errorf("no matching blocks")
		} else {
			err = fetchRange(ctx, info.DownloadURL, out, start, end, info.FileSize)
		}
		if err != nil {
			return err
		}
		if report != nil {
			report(DownloadProgress{Downloaded: end, Total: info.FileSize, Percent: int(end * 100 / info.FileSize), Path: dest})
		}
	}
	return out.Sync()
}

func fetchRange(ctx context.Context, url string, out io.Writer, start, end, total int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end-1))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusPartialContent || res.Header.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", start, end-1, total) {
		return fmt.Errorf("range unavailable")
	}
	_, err = io.CopyN(out, res.Body, end-start)
	return err
}
