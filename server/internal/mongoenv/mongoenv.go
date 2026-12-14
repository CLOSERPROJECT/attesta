// Package mongoenv resolves the Mongo connection string shared by the server, seed commands, and integration tests.
package mongoenv

import "os"

// directConnection is needed on the host: the replica-set member advertises the in-network name "mongodb", which only resolves inside Docker.
const defaultURI = "mongodb://localhost:27017/?directConnection=true"

// URI returns MONGODB_URI, or a host-local default when it is unset or empty.
func URI() string {
	if value := os.Getenv("MONGODB_URI"); value != "" {
		return value
	}
	return defaultURI
}
