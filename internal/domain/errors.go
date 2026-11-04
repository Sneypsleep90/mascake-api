package domain

import "errors"

var (
	ErrInvalidInput           = errors.New("invalid input")
	ErrInvalidRole            = errors.New("invalid role")
	ErrInvalidOrderStatus     = errors.New("invalid order status")
	ErrInvalidOrderTransition = errors.New("invalid order status transition")
	ErrUserNotFound           = errors.New("user not found")
	ErrCakeNotFound           = errors.New("cake not found")
	ErrOrderNotFound          = errors.New("order not found")
	ErrEmailAlreadyExists     = errors.New("email already exists")
	ErrInvalidCredentials     = errors.New("invalid email or password")
	ErrForbidden              = errors.New("forbidden")
	ErrCakeInactive           = errors.New("cake is inactive")
	ErrCannotOrderOwnCake     = errors.New("a seller cannot order their own cake")
	ErrOrderConflict          = errors.New("order status was changed by another request")
)
