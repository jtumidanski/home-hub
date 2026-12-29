package downstream

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// Error is a failed downstream call. It keeps no cause: a transport error
// holds the URL, whose query can carry a tool argument.
type Error struct {
	Status    int // 0 for a timeout or a connection failure
	Message   string
	RequestID string
}

// Error returns the text an agent is given. Only a 4xx carries the service's
// message.
func (e *Error) Error() string {
	switch {
	case e.Status == http.StatusUnauthorized:
		return "Authorization expired. Retry the call."
	case e.Status >= 400 && e.Status < 500:
		return fmt.Sprintf("%d: %s", e.Status, e.Message)
	default:
		return Unavailable(e.RequestID)
	}
}

// Unavailable is the text for a failure whose cause an agent is not told.
func Unavailable(requestID string) string {
	return "The service is unavailable. Request ID: " + requestID
}

// errorMessage reads the first JSON:API error in body: its detail, else its
// title, else the status text.
func errorMessage(status int, body []byte) string {
	var doc struct {
		Errors []struct {
			Title  string `json:"title"`
			Detail string `json:"detail"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(body, &doc); err == nil && len(doc.Errors) > 0 {
		if first := doc.Errors[0]; first.Detail != "" {
			return first.Detail
		} else if first.Title != "" {
			return first.Title
		}
	}
	return http.StatusText(status)
}
