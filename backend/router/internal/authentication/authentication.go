package authentication

import "net/http"

// AuthCheck
/**
 * Calls the checker, if not then returns out, else return the function we want
 */
func AuthCheck(next http.HandlerFunc) http.HandlerFunc {
	// returns an anonymous function that matches handler sent inn as parameter
	return func(w http.ResponseWriter, r *http.Request) {
		// If not ok, then we jump out, currently commented out until implemented correctly
		/*if !checkAuth(w, r) {
			return
		}*/
		// Else, continue as normal
		next(w, r)
	}
}

// checkAuth
/**
 * Checks the authentication of request
 */
func checkAuth(w http.ResponseWriter, r *http.Request) bool {
	//apiKey := r.Header.Get("Authorization")
	//ctx := r.Context()

	// Found, so true
	return true
}
