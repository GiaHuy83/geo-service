package domain

import "errors"

var (
	ErrInvalidCoordinate   = errors.New("invalid coordinate")
	ErrInvalidInput        = errors.New("invalid input")
	ErrUnauthorized        = errors.New("unauthorized")
	ErrMatrixLimitExceeded = errors.New("matrix size exceeds maximum 25x25 limit")
	ErrDistanceExceeded    = errors.New("delivery distance exceeds maximum allowed distance")
	ErrRuleNotFound        = errors.New("shipping pricing rule not found")
	ErrGeocodeNotFound     = errors.New("address or location not found")
	ErrUpstreamFailure     = errors.New("upstream routing/geocoding provider error")
)
