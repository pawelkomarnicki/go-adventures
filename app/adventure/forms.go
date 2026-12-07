package adventure

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
)

func trimmedFormValue(r *http.Request, name string) string {
	return strings.TrimSpace(r.FormValue(name))
}

func parseFormInt(r *http.Request, name string, lo, hi int) (int, error) {
	n, err := strconv.Atoi(trimmedFormValue(r, name))
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("%s must be between %d and %d", name, lo, hi)
	}
	return n, nil
}

func writeFormError(w http.ResponseWriter, err error) {
	http.Error(w, err.Error(), http.StatusUnprocessableEntity)
}

func downloadMarkdown(w http.ResponseWriter, name, content string) {
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	if _, err := io.WriteString(w, content); err != nil {
		log.Printf("write Markdown download: %v", err)
	}
}

func parseOptionalFormInt(r *http.Request, name string, minimum, maximum int) (int, error) {
	if trimmedFormValue(r, name) == "" {
		return 0, nil
	}
	return parseFormInt(r, name, minimum, maximum)
}
