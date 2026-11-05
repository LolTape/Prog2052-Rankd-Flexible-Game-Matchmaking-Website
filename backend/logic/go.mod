module logic

go 1.26.4

require (
	backend/couchdb v0.0.0
	github.com/go-kivik/kivik/v4 v4.5.2
	github.com/google/uuid v1.6.0
	github.com/joho/godotenv v1.5.1
	golang.org/x/crypto v0.33.0
)

require (
	golang.org/x/net v0.35.0 // indirect
	golang.org/x/sync v0.11.0 // indirect
)

replace backend/couchdb => ../couchdb
