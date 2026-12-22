package main

import (
	"fmt"
	"log"
	"net/http"
)

func logRequestError(r *http.Request, err error, message string, args ...interface{}) {
	if err == nil {
		return
	}
	summary := fmt.Sprintf(message, args...)
	if r == nil {
		log.Printf("%s: %v", summary, err)
		return
	}
	path := ""
	if r.URL != nil {
		path = r.URL.Path
	}
	log.Printf("%s %s: %s: %v", r.Method, path, summary, err)
}

func logAndHTTPError(w http.ResponseWriter, r *http.Request, status int, userMessage string, err error, message string, args ...interface{}) {
	logRequestError(r, err, message, args...)
	http.Error(w, userMessage, status)
}
