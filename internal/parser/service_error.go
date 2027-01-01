package parser

import "strings"

type ServiceError struct {
	Message string
}

func (e *ServiceError) Error() string {
	return e.Message
}

func (e *ServiceError) Private() bool {
	return strings.Contains(strings.ToLower(e.Message), "is private")
}

func (e *ServiceError) Limited() bool {
	return strings.Contains(strings.ToLower(e.Message), "too many requests")
}

func (e *ServiceError) NotFound() bool {
	return strings.Contains(strings.ToLower(e.Message), "not found")
}
