package main

import (
	"net/http"
)

func main() {
	// Serve a single index.html file for the root path
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "rummy-game/public/index.html")
	})

	// Start the server on port 8080
	http.ListenAndServe(":8080", nil)
}
