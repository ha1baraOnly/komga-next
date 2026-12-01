package dto

// PurgeErrorBooksRequest is the request body for POST /api/v1/books/purge-errors.
// If LibraryIDs is empty, all libraries are targeted.
type PurgeErrorBooksRequest struct {
	LibraryIDs []string `json:"libraryIds,omitempty"`
}
