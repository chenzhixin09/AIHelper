package file

import "errors"

var (
	ErrRAGNotConfigured       = errors.New("rag not configured")
	ErrMissingUploadFile      = errors.New("missing upload file")
	ErrFileTooLarge           = errors.New("file too large")
	ErrExtensionNotAllowed    = errors.New("extension not allowed")
	ErrDocNotFound            = errors.New("doc not found")
	ErrPublisherNotConfigured = errors.New("rag publisher not configured")
	ErrSaveDoc                = errors.New("save doc")
	ErrPublishIndex           = errors.New("publish index")
	ErrDeleteVector           = errors.New("delete vector")
	ErrDeleteDoc              = errors.New("delete doc")
	ErrListDocs               = errors.New("list docs")
	ErrEmptyDocID             = errors.New("empty doc id")
)
