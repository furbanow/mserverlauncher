package app

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
)

// The needs declared in the catalogue are sometimes incomplete: a mod without
// what it needs stops the server at once. The jar itself also tells them, and
// reading this only takes a few small parts of the file.

const remoteBlock = 64 << 10

// remoteFile reads parts of a file of a site.
type remoteFile struct {
	ctx    context.Context
	url    string
	size   int64
	blocks map[int64][]byte
	err    error // network error, which zip hides
}

func (f *remoteFile) block(n int64) ([]byte, error) {
	if b, ok := f.blocks[n]; ok {
		return b, nil
	}
	req, err := http.NewRequestWithContext(f.ctx, http.MethodGet, f.url, nil)
	if err != nil {
		return nil, err
	}
	first, last := n*remoteBlock, min((n+1)*remoteBlock, f.size)-1
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", first, last))
	resp, err := metaClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		return nil, &statusError{resp.StatusCode, req.URL.Host, resp.Status}
	}
	b := make([]byte, last-first+1)
	if _, err := io.ReadFull(resp.Body, b); err != nil {
		return nil, err
	}
	f.blocks[n] = b
	return b, nil
}

func (f *remoteFile) ReadAt(p []byte, off int64) (int, error) {
	done := 0
	for done < len(p) {
		pos := off + int64(done)
		if pos >= f.size {
			return done, io.EOF
		}
		b, err := f.block(pos / remoteBlock)
		if err != nil {
			f.err = err
			return done, err
		}
		done += copy(p[done:], b[pos%remoteBlock:])
	}
	return done, nil
}

// Libraries that mods forget to declare, by the names used inside the jars.
// Fabric API is made of many modules, which can each be named.
var implicitNeeds = []struct {
	name    *regexp.Regexp
	project string
}{
	{regexp.MustCompile(`^fabric(-api|-[a-z0-9-]+-v\d+)?$`), "P7dR8mSH"},
	{regexp.MustCompile(`^fabric-language-kotlin$`), "Ha28R6CL"},
}

// needsInJar returns the projects needed according to the jar. Only network errors matter.
func needsInJar(ctx context.Context, file modrinthFile) ([]string, error) {
	remote := &remoteFile{ctx: ctx, url: file.Url, size: file.Size, blocks: map[int64][]byte{}}
	var info struct {
		Depends map[string]json.RawMessage `json:"depends"`
	}
	z, err := zip.NewReader(remote, file.Size)
	if err == nil {
		var f io.ReadCloser
		if f, err = z.Open("fabric.mod.json"); err == nil {
			err = json.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&info)
			f.Close()
		}
	}
	if err = errors.Join(remote.err, ctx.Err()); err != nil {
		return nil, err
	}
	var needs []string
	for _, n := range implicitNeeds {
		for name := range info.Depends {
			if n.name.MatchString(name) {
				needs = append(needs, n.project)
				break
			}
		}
	}
	return needs, nil
}
