package entity

import (
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

const (
	InvertidaEventTypeSpotFuture   = "SPOT_FUTURE"
	InvertidaEventTypeFutureFuture = "FUTURE_FUTURE"
)

type InvertidaEventEntity struct {
	Unique         string             `json:"unique" bson:"-"`
	OpportunityKey string             `json:"opportunity_key" bson:"opportunity_key"`
	EventType      string             `json:"event_type" bson:"event_type"`
	Ticker         string             `json:"ticker" bson:"ticker"`
	Exchange       string             `json:"exchange,omitempty" bson:"exchange,omitempty"`
	Strategy       string             `json:"strategy,omitempty" bson:"strategy,omitempty"`
	BuyExchange    string             `json:"buyExchange,omitempty" bson:"buyExchange,omitempty"`
	SellExchange   string             `json:"sellExchange,omitempty" bson:"sellExchange,omitempty"`
	BuyPrice       float64            `json:"buyPrice" bson:"buyPrice"`
	SellPrice      float64            `json:"sellPrice" bson:"sellPrice"`
	CreatedAt      string             `json:"created_at" bson:"created_at"`
	DetectedAt     primitive.DateTime `json:"detected_at" bson:"detected_at"`
	TimeStamp      primitive.DateTime `json:"timestamp" bson:"timestamp"`
	ExpiresAt      primitive.DateTime `json:"expires_at" bson:"expires_at"`
}

func NewInvertidaEventEntity(
	opportunityKey string,
	eventType string,
	ticker string,
	exchange string,
	strategy string,
	buyExchange string,
	sellExchange string,
	buyPrice float64,
	sellPrice float64,
	detectedAt time.Time,
	expiresAt time.Time,
) *InvertidaEventEntity {
	now := pkg.GetNowInSaoPaulo()
	if detectedAt.IsZero() {
		detectedAt = now
	}
	if expiresAt.IsZero() {
		expiresAt = detectedAt.Add(4 * time.Hour)
	}

	return &InvertidaEventEntity{
		OpportunityKey: opportunityKey,
		EventType:      eventType,
		Ticker:         ticker,
		Exchange:       exchange,
		Strategy:       strategy,
		BuyExchange:    buyExchange,
		SellExchange:   sellExchange,
		BuyPrice:       buyPrice,
		SellPrice:      sellPrice,
		CreatedAt:      detectedAt.In(pkg.GetNowInSaoPaulo().Location()).Format(pkg.DEFAULT_DATE_TIME_FORMAT),
		DetectedAt:     primitive.NewDateTimeFromTime(detectedAt),
		TimeStamp:      primitive.NewDateTimeFromTime(now),
		ExpiresAt:      primitive.NewDateTimeFromTime(expiresAt),
	}
}
