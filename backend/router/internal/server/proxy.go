package server

import (
	"context"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"

	"router/internal/authentication"
)

// targetKey is the context key holding the backend address for this request.
type targetKey struct{}

// Proxy forwards requests (plain HTTP and WebSockets) to a backend chosen per request.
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
			pr.SetXForwarded()       // X-Forwarded-For / -Host / -Proto

			// Identity for the backend. Clients may not set this themselves:
			// drop whatever came in, then set it only for authenticated requests.
			pr.Out.Header.Del("X-User-ID")
			if user, ok := authentication.UserFrom(pr.In.Context()); ok {
				pr.Out.Header.Set("X-User-ID", user)
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("proxy failed for %s %s: %v", r.Method, r.URL.Path, err)
			http.Error(w, "backend unavailable", http.StatusBadGateway)
		},
	}
	return &Proxy{rp: rp}
}

// To forwards this request to addr, e.g. "10.0.0.5:8080".
// For a WebSocket, this call blocks until the connection closes.
func (p *Proxy) To(w http.ResponseWriter, r *http.Request, addr string) {
	ctx := context.WithValue(r.Context(), targetKey{}, addr)
	p.rp.ServeHTTP(w, r.WithContext(ctx))
}
