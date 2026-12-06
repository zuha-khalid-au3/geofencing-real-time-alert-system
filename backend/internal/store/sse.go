package store

import (
	"fmt"
	"net/http"
)

func (s *Store) SSE(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	f, ok := w.(http.Flusher)
	if !ok {
		return
	}
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)
	fmt.Fprint(w, ": connected\n\n")
	f.Flush()
	for {
		select {
		case msg := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", msg)
			f.Flush()
		case <-r.Context().Done():
			return
		}
	}
}
