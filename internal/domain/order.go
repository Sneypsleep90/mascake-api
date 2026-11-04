package domain

import (
	"math"
	"time"

	"github.com/google/uuid"
)

type OrderStatus string

const (
	OrderStatusNew       OrderStatus = "NEW"
	OrderStatusAccepted  OrderStatus = "ACCEPTED"
	OrderStatusRejected  OrderStatus = "REJECTED"
	OrderStatusCompleted OrderStatus = "COMPLETED"
)

type Order struct {
	ID         uuid.UUID
	CakeID     uuid.UUID
	CustomerID uuid.UUID
	SellerID   uuid.UUID
	Price      float64
	Status     OrderStatus
	CreatedAt  time.Time
}

func (s OrderStatus) Valid() bool {
	switch s {
	case OrderStatusNew, OrderStatusAccepted, OrderStatusRejected, OrderStatusCompleted:
		return true
	default:
		return false
	}
}

func (o Order) Validate() error {
	if o.ID == uuid.Nil || o.CakeID == uuid.Nil || o.CustomerID == uuid.Nil || o.SellerID == uuid.Nil ||
		o.Price <= 0 || math.IsNaN(o.Price) || math.IsInf(o.Price, 0) {
		return ErrInvalidInput
	}
	if o.CustomerID == o.SellerID {
		return ErrCannotOrderOwnCake
	}
	if !o.Status.Valid() {
		return ErrInvalidOrderStatus
	}
	return nil
}

func (o Order) CanTransitionTo(next OrderStatus) bool {
	switch o.Status {
	case OrderStatusNew:
		return next == OrderStatusAccepted || next == OrderStatusRejected
	case OrderStatusAccepted:
		return next == OrderStatusCompleted
	default:
		return false
	}
}

func (o Order) TransitionTo(next OrderStatus) (Order, error) {
	if !next.Valid() {
		return Order{}, ErrInvalidOrderStatus
	}
	if !o.CanTransitionTo(next) {
		return Order{}, ErrInvalidOrderTransition
	}
	o.Status = next
	return o, nil
}
