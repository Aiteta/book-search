// Package stage streams the Open Library dumps (gzip, never unpacked to disk) into SQLite
// staging files under work/build/<date>/.
package stage

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"database/sql"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"sync"

	_ "modernc.org/sqlite"
)

// OpenGz returns a decompressed stream. The system gzip (zlib) is about 2.4x faster than
// compress/gzip on this Mac (1.2 GB/s vs 0.49 GB/s measured), so it is used when present.
func OpenGz(path string) (io.ReadCloser, error) {
	if gz, err := exec.LookPath("gzip"); err == nil {
		cmd := exec.Command(gz, "-dc", path)
		out, err := cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		return &cmdReader{out, cmd}, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	z, err := gzip.NewReader(bufio.NewReaderSize(f, 1<<20))
	if err != nil {
		f.Close()
		return nil, err
	}
	return &gzReader{z, f}, nil
}

type cmdReader struct {
	io.ReadCloser
	cmd *exec.Cmd
}

func (c *cmdReader) Close() error {
	c.ReadCloser.Close()
	if err := c.cmd.Wait(); err != nil {
		return fmt.Errorf("gzip: %w", err)
	}
	return nil
}

type gzReader struct {
	*gzip.Reader
	f *os.File
}

func (g *gzReader) Close() error { g.Reader.Close(); return g.f.Close() }

// Lines reads a gzip file line by line and hands batches of lines to `workers` goroutines.
// fn is called concurrently; each call gets its own batch (a slice of lines that stay valid
// only during the call).
func Lines(path string, workers int, fn func(worker int, lines [][]byte)) (int64, error) {
	r, err := OpenGz(path)
	if err != nil {
		return 0, err
	}
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	type batch struct {
		buf   []byte
		lines [][]byte
	}
	ch := make(chan *batch, workers*2)
	pool := sync.Pool{New: func() any { return &batch{buf: make([]byte, 0, 8<<20)} }}
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for b := range ch {
				fn(w, b.lines)
				b.buf = b.buf[:0]
				b.lines = b.lines[:0]
				pool.Put(b)
			}
		}(w)
	}
	br := bufio.NewReaderSize(r, 4<<20)
	var n int64
	cur := pool.Get().(*batch)
	var rerr error
	for {
		line, err := br.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			// a very long line: collect it whole
			full := append([]byte(nil), line...)
			for err == bufio.ErrBufferFull {
				line, err = br.ReadSlice('\n')
				full = append(full, line...)
			}
			line = full
		}
		if len(line) > 0 {
			line = bytes.TrimRight(line, "\r\n")
			start := len(cur.buf)
			if cap(cur.buf)-start < len(line) && start > 0 {
				ch <- cur
				cur = pool.Get().(*batch)
				start = 0
			}
			cur.buf = append(cur.buf, line...)
			cur.lines = append(cur.lines, cur.buf[start:start+len(line)])
			n++
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			rerr = err
			break
		}
	}
	if len(cur.lines) > 0 {
		ch <- cur
	}
	close(ch)
	wg.Wait()
	if cerr := r.Close(); rerr == nil {
		rerr = cerr
	}
	return n, rerr
}

// Fields splits a dump line: type, key, revision, last modified, JSON.
func Fields(line []byte) (typ, key, js []byte, ok bool) {
	var f [5][]byte
	i := 0
	for i < 4 {
		j := bytes.IndexByte(line, '\t')
		if j < 0 {
			return nil, nil, nil, false
		}
		f[i] = line[:j]
		line = line[j+1:]
		i++
	}
	return f[0], f[1], line, true
}

// KeyNum parses "/works/OL123W" (any prefix) into 123; 0 if malformed.
func KeyNum(k string) uint32 {
	i := len(k) - 2
	for i >= 0 && k[i] >= '0' && k[i] <= '9' {
		i--
	}
	if i < 1 || k[i] != 'L' || k[i-1] != 'O' {
		return 0
	}
	v, err := strconv.ParseUint(k[i+1:len(k)-1], 10, 32)
	if err != nil {
		return 0
	}
	return uint32(v)
}

// KeyKind returns 'W', 'M', 'A' (works, books, authors) or 0.
func KeyKind(k string) byte {
	if len(k) < 4 {
		return 0
	}
	switch {
	case len(k) > 7 && k[:7] == "/works/":
		return 'W'
	case len(k) > 7 && k[:7] == "/books/":
		return 'M'
	case len(k) > 9 && k[:9] == "/authors/":
		return 'A'
	}
	return 0
}

// OpenWrite opens a SQLite file for bulk loading.
func OpenWrite(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	for _, s := range []string{"pragma journal_mode=off", "pragma synchronous=off", "pragma page_size=16384",
		"pragma cache_size=-2000000", "pragma temp_store=file", "pragma locking_mode=exclusive"} {
		if _, err := db.Exec(s); err != nil {
			db.Close()
			return nil, err
		}
	}
	return db, nil
}

// OpenRO opens a SQLite file read-only.
func OpenRO(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return nil, err
	}
	db.Exec("pragma cache_size=-1000000")
	return db, nil
}

// Inserter batches rows into one table from many goroutines through one writer goroutine.
type Inserter struct {
	ch   chan []any
	done chan error
	n    int64
}

// NewInserter starts a writer for "insert into table values (?,...)" with ncol columns.
func NewInserter(db *sql.DB, table string, ncol int) *Inserter {
	ins := &Inserter{ch: make(chan []any, 64), done: make(chan error, 1)}
	q := "insert into " + table + " values (?"
	for i := 1; i < ncol; i++ {
		q += ",?"
	}
	q += ")"
	go func() {
		var err error
		var tx *sql.Tx
		var st *sql.Stmt
		begin := func() {
			if err != nil {
				return
			}
			tx, err = db.Begin()
			if err == nil {
				st, err = tx.Prepare(q)
			}
		}
		begin()
		inTx := 0
		for rows := range ins.ch {
			if err != nil {
				continue
			}
			for i := 0; i+ncol <= len(rows); i += ncol {
				if _, e := st.Exec(rows[i : i+ncol]...); e != nil {
					err = fmt.Errorf("%s: %w", table, e)
					break
				}
				ins.n++
				inTx++
			}
			if inTx > 500000 && err == nil {
				st.Close()
				err = tx.Commit()
				inTx = 0
				begin()
			}
		}
		if err == nil {
			st.Close()
			err = tx.Commit()
		} else if tx != nil {
			tx.Rollback()
		}
		ins.done <- err
	}()
	return ins
}

// Add queues a flat slice of rows (len = k*ncol). The slice must not be reused.
func (i *Inserter) Add(rows []any) {
	if len(rows) > 0 {
		i.ch <- rows
	}
}

// Close waits for the writer and returns its error and the row count.
func (i *Inserter) Close() (int64, error) {
	close(i.ch)
	err := <-i.done
	return i.n, err
}
