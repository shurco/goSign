package handlers

import "sync"

// onePerKey lets every key be here once, so that nobody takes all places. The zero value is ready.
type onePerKey struct {
	mu   sync.Mutex
	here map[string]struct{}
}

// enter takes the key. false if it is here already. The caller calls leave.
func (o *onePerKey) enter(key string) (leave func(), ok bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if _, isHere := o.here[key]; isHere {
		return nil, false
	}
	if o.here == nil {
		o.here = map[string]struct{}{}
	}
	o.here[key] = struct{}{}
	return func() {
		o.mu.Lock()
		defer o.mu.Unlock()
		delete(o.here, key)
	}, true
}
