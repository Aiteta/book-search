package stage

import (
	"encoding/json"
	"sync"
)

// Keys holds redirects and deletes for works (W), editions (M) and authors (A).
type Keys struct {
	redir map[byte]map[uint32]uint32
	del   map[byte]map[uint32]bool
	Stats map[string]int
}

func newKeys() *Keys {
	k := &Keys{redir: map[byte]map[uint32]uint32{}, del: map[byte]map[uint32]bool{}, Stats: map[string]int{}}
	for _, c := range []byte("WMA") {
		k.redir[c] = map[uint32]uint32{}
		k.del[c] = map[uint32]bool{}
	}
	return k
}

// Resolve follows redirects (multi-hop). It returns 0 for a deleted key, a loop, or a
// chain longer than 30 hops.
func (k *Keys) Resolve(kind byte, id uint32) uint32 {
	if id == 0 {
		return 0
	}
	r := k.redir[kind]
	for hops := 0; hops <= 30; hops++ {
		if k.del[kind][id] {
			return 0
		}
		next, ok := r[id]
		if !ok {
			return id
		}
		if next == id {
			return 0
		}
		id = next
	}
	return 0 // loop or absurd chain
}

// Deleted reports whether a key is in the deletes dump.
func (k *Keys) Deleted(kind byte, id uint32) bool { return k.del[kind][id] }

// Redirected reports whether a key is a redirect source.
func (k *Keys) Redirected(kind byte, id uint32) bool { _, ok := k.redir[kind][id]; return ok }

// LoadKeys reads the redirects and deletes dumps.
func LoadKeys(redirects, deletes string) (*Keys, error) {
	k := newKeys()
	var mu sync.Mutex
	_, err := Lines(redirects, 8, func(_ int, lines [][]byte) {
		type pair struct {
			kind     byte
			src, dst uint32
		}
		var ps []pair
		bad := 0
		for _, l := range lines {
			_, key, js, ok := Fields(l)
			if !ok {
				bad++
				continue
			}
			kind := KeyKind(string(key))
			if kind == 0 {
				continue
			}
			var v struct {
				Location string `json:"location"`
			}
			if json.Unmarshal(js, &v) != nil || KeyKind(v.Location) != kind {
				bad++
				continue
			}
			ps = append(ps, pair{kind, KeyNum(string(key)), KeyNum(v.Location)})
		}
		mu.Lock()
		for _, p := range ps {
			if p.src != 0 && p.dst != 0 {
				k.redir[p.kind][p.src] = p.dst
				k.Stats["redirect "+string(p.kind)]++
			}
		}
		k.Stats["redirect bad"] += bad
		mu.Unlock()
	})
	if err != nil {
		return nil, err
	}
	_, err = Lines(deletes, 8, func(_ int, lines [][]byte) {
		type one struct {
			kind byte
			id   uint32
		}
		var ds []one
		for _, l := range lines {
			_, key, _, ok := Fields(l)
			if !ok {
				continue
			}
			kind := KeyKind(string(key))
			if kind == 0 {
				continue
			}
			ds = append(ds, one{kind, KeyNum(string(key))})
		}
		mu.Lock()
		for _, d := range ds {
			k.del[d.kind][d.id] = true
			k.Stats["delete "+string(d.kind)]++
		}
		mu.Unlock()
	})
	if err != nil {
		return nil, err
	}
	// chain statistics
	for _, kind := range []byte("WMA") {
		loops, long := 0, 0
		for src := range k.redir[kind] {
			id, hops := src, 0
			for ; hops <= 30; hops++ {
				next, ok := k.redir[kind][id]
				if !ok {
					break
				}
				id = next
			}
			if hops > 30 {
				loops++
			} else if hops > 1 {
				long++
			}
		}
		k.Stats["redirect loops "+string(kind)] = loops
		k.Stats["redirect multi-hop "+string(kind)] = long
	}
	return k, nil
}
