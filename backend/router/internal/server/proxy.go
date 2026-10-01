package server

import (
	"context"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
)

// targetKey is the context key holding the backend address for this request.
type targetKey struct{}

// Proxy forwards requests (including WebSockets) to a backend chosen per request.
type Proxy struct {
	rp *httputil.ReverseProxy
}

func NewProxy() *Proxy {
	rp := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			addr, ok := pr.In.Context().Value(targetKey{}).(string)
			if !ok {
				log.Println("proxy: no target address on context")
				return
			}
			target, err := url.Parse("http://" + addr)
			if err != nil {
				log.Println("proxy: bad address", addr, err)
				return
			}

			pr.SetURL(target)        // send the request to the backend
			pr.Out.Host = pr.In.Host // keep original Host (WebSocket origin check)
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("proxy failed for %s: %v", r.URL.Path, err)
			http.Error(w, "backend unavailable", http.StatusBadGateway)
		},
	}
	return &Proxy{rp: rp}
}

// To forwards this request to addr, e.g. "10.0.0.21:8080".
// For a WebSocket, this call blocks until the connection closes.
func (p *Proxy) To(w http.ResponseWriter, r *http.Request, addr string) {
	ctx := context.WithValue(r.Context(), targetKey{}, addr)
	p.rp.ServeHTTP(w, r.WithContext(ctx))
}
