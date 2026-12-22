package middleware

import "github.com/go-chi/chi/v5/middleware"

// CompressJSON gzips JSON responses for clients that accept it. Streams and images are sent as they are.
var CompressJSON = middleware.Compress(5, "application/json")
