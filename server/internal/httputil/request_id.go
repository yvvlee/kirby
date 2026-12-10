package httputil

// RequestIDHeader is the HTTP and transport header carrying the request correlation ID.
const RequestIDHeader = "X-Request-ID"

// ValidRequestID reports whether value is a safe, bounded correlation identifier.
func ValidRequestID(value string) bool {
	if value == "" || len(value) > 128 {
		return false
	}
	for _, character := range value {
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9' {
			continue
		}
		switch character {
		case '.', '_', ':', '-':
		default:
			return false
		}
	}
	return true
}
