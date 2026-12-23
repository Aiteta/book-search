package stage

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type filesXML struct {
	Files []struct {
		Name string `xml:"name,attr"`
		Size int64  `xml:"size"`
		MD5  string `xml:"md5"`
	} `xml:"file"`
}

// Verify checks the md5 of each named dump file against archive.org's files.xml. Results
// are cached in cacheFile by name, size and modification time, so a rerun does not re-read
// 18 GB.
func Verify(dir string, names []string, cacheFile string) (map[string]string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "files.xml"))
	if err != nil {
		return nil, err
	}
	var fx filesXML
	if err := xml.Unmarshal(raw, &fx); err != nil {
		return nil, fmt.Errorf("files.xml: %w", err)
	}
	want := map[string]string{}
	for _, f := range fx.Files {
		want[f.Name] = strings.ToLower(f.MD5)
	}
	cache := map[string]bool{}
	if b, err := os.ReadFile(cacheFile); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			cache[l] = true
		}
	}
	out := map[string]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	var firstErr error
	var newLines []string
	for _, name := range names {
		w, ok := want[name]
		if !ok {
			return nil, fmt.Errorf("%s is not listed in files.xml", name)
		}
		p := filepath.Join(dir, name)
		fi, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		sig := fmt.Sprintf("%s %d %d %s", name, fi.Size(), fi.ModTime().Unix(), w)
		if cache[sig] {
			out[name] = "ok (cached)"
			continue
		}
		wg.Add(1)
		go func(name, p, w, sig string) {
			defer wg.Done()
			f, err := os.Open(p)
			if err != nil {
				mu.Lock()
				firstErr = err
				mu.Unlock()
				return
			}
			defer f.Close()
			h := md5.New()
			io.Copy(h, f)
			got := hex.EncodeToString(h.Sum(nil))
			mu.Lock()
			defer mu.Unlock()
			if got != w {
				out[name] = "MISMATCH " + got
				if firstErr == nil {
					firstErr = fmt.Errorf("%s: md5 %s, files.xml says %s", name, got, w)
				}
				return
			}
			out[name] = "ok"
			newLines = append(newLines, sig)
		}(name, p, w, sig)
	}
	wg.Wait()
	if len(newLines) > 0 {
		f, err := os.OpenFile(cacheFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintln(f, strings.Join(newLines, "\n"))
			f.Close()
		}
	}
	return out, firstErr
}
