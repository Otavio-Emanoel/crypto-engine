package entity

import (
	"github.com/Otavio-Emanoel/crypto-engine/internal/application/fee"
	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type FeeInfoEntity struct {
	Base               string  `json:"base" bson:"base"`
	BuyMinWithdraw     float64 `json:"buy_min_withdraw" bson:"buy_min_withdraw"`
	BuyFee             float64 `json:"buy_fee" bson:"buy_fee"`
	BuyWarningMessage  string  `json:"buy_warning_message" bson:"buy_warning_message"`
	BuyLinkFee         string  `json:"buy_link_fee" bson:"buy_link_fee"`
	SellMinWithdraw    float64 `json:"sell_min_withdraw" bson:"sell_min_withdraw"`
	SellFee            float64 `json:"sell_fee" bson:"sell_fee"`
	SellWarningMessage string  `json:"sell_warning_message" bson:"sell_warning_message"`
	SellLinkFee        string  `json:"sell_link_fee" bson:"sell_link_fee"`
}

type OperationEntity struct {
	Unique               string             `json:"unique" `
	HtmlMessage          string             `json:"html_message"  bson:"html_message"`
	Ticker               string             `json:"ticker" bson:"ticker"`
	BestBuyExchangeName  string             `json:"best_buy_exchange_name" bson:"best_buy_exchange_name"`
	BestSellExchangeName string             `json:"best_sell_exchange_name" bson:"best_sell_exchange_name"`
	MinPriceAsk          float64            `json:"min_price_ask" bson:"min_price_ask"`
	MaxPriceBid          float64            `json:"max_price_bid" bson:"max_price_bid"`
	BestBuyExchangeLink  string             `json:"best_buy_exchange_link" bson:"best_buy_exchange_link"`
	BestSellExchangeLink string             `json:"best_sell_exchange_link" bson:"best_sell_exchange_link"`
	VolumeBestBuy        float64            `json:"volume_best_buy" bson:"volume_best_buy"`
	VolumeBestSell       float64            `json:"volume_best_sell" bson:"volume_best_sell"`
	CommonNetworks       []string           `json:"common_networks" bson:"common_networks"`
	ProfitPercentAskBid  float64            `json:"profit_percent_ask_bid" bson:"profit_percent_ask_bid"`
	SpreadExit           float64            `json:"spread_exit" bson:"spread_exit"`
	Invertidas           int                `json:"invertidas" bson:"invertidas"`
	FeePrice             float64            `json:"fee_price" bson:"fee_price"`
	FeeDetails           FeeInfoEntity      `json:"fee_details" bson:"fee_details"`
	CreatedAt            string             `json:"created_at" bson:"created_at"`
	TimeStamp            primitive.DateTime `json:"timestamp" bson:"timestamp"`
}

// GetTicker implementa a interface MonitorData para OperationEntity
func (o *OperationEntity) GetTicker() string {
	return o.Ticker
}

type FutureOperationEntity struct {
	Unique               string             `json:"unique" bson:"unique"`
	Ticker               string             `json:"ticker" bson:"ticker"`
	SpotPrice            float64            `json:"spotPrice" bson:"spotPrice"`
	FuturePrice          float64            `json:"futurePrice" bson:"futurePrice"`
	EntrySpotAsk         float64            `json:"entrySpotAsk" bson:"entrySpotAsk"`
	EntryFutureBid       float64            `json:"entryFutureBid" bson:"entryFutureBid"`
	ExitSpotBid          float64            `json:"exitSpotBid" bson:"exitSpotBid"`
	ExitFutureAsk        float64            `json:"exitFutureAsk" bson:"exitFutureAsk"`
	Spread               float64            `json:"spread" bson:"spread"`
	SpreadPercentage     float64            `json:"spreadPercentage" bson:"spreadPercentage"`
	SpreadExit           float64            `json:"spreadExit" bson:"spreadExit"`
	SpreadExitPercentage float64            `json:"spreadExitPercentage" bson:"spreadExitPercentage"`
	Strategy             string             `json:"strategy" bson:"strategy"`
	FundingRate          float64            `json:"fundingRate" bson:"fundingRate"`
	AnnualizedROI        float64            `json:"annualizedROI" bson:"annualizedROI"`
	IsProfitable         bool               `json:"isProfitable" bson:"isProfitable"`
	Exchange             string             `json:"exchange" bson:"exchange"`
	Volume               float64            `json:"volume" bson:"volume"`
	VolumeBestBuy        float64            `json:"volume_best_buy" bson:"volume_best_buy"`
	VolumeBestSell       float64            `json:"volume_best_sell" bson:"volume_best_sell"`
	Volume24hBuy         float64            `json:"volume_24h_buy" bson:"volume_24h_buy"`
	Volume24hSell        float64            `json:"volume_24h_sell" bson:"volume_24h_sell"`
	Invertidas4h         int                `json:"invertidas_4h" bson:"-"`
	ExitSpreadHits4h     int                `json:"exit_spread_hits_4h" bson:"-"`
	InvertidasByHour        []int              `json:"invertidasByHour" bson:"-"`
	LastInvertidaAt         string             `json:"last_invertida_at" bson:"-"`
	LastInvertidaDurationSec int                `json:"last_invertida_duration_sec" bson:"-"`
	WindowStart          string             `json:"windowStart,omitempty" bson:"windowStart,omitempty"`
	WindowEnd            string             `json:"windowEnd,omitempty" bson:"windowEnd,omitempty"`
	EntryBestAt          string             `json:"entryBestAt,omitempty" bson:"entryBestAt,omitempty"`
	ExitBestAt           string             `json:"exitBestAt,omitempty" bson:"exitBestAt,omitempty"`
	UpdateCount          int                `json:"updateCount,omitempty" bson:"updateCount,omitempty"`
	CreatedAt            string             `json:"created_at" bson:"created_at"`
	TimeStamp            primitive.DateTime `json:"timestamp" bson:"timestamp"`
}

// GetTicker implementa a interface MonitorData para FutureOperationEntity
func (f *FutureOperationEntity) GetTicker() string {
	return f.Ticker
}

type FutureFutureOperationEntity struct {
	Unique               string             `json:"unique" bson:"unique"`
	Ticker               string             `json:"ticker" bson:"ticker"`
	BuyExchange          string             `json:"buyExchange" bson:"buyExchange"`
	SellExchange         string             `json:"sellExchange" bson:"sellExchange"`
	BuyFuturePrice       float64            `json:"buyFuturePrice" bson:"buyFuturePrice"`
	SellFuturePrice      float64            `json:"sellFuturePrice" bson:"sellFuturePrice"`
	EntryBuyAsk          float64            `json:"entryBuyAsk" bson:"entryBuyAsk"`
	EntrySellBid         float64            `json:"entrySellBid" bson:"entrySellBid"`
	ExitBuyBid           float64            `json:"exitBuyBid" bson:"exitBuyBid"`
	ExitSellAsk          float64            `json:"exitSellAsk" bson:"exitSellAsk"`
	Spread               float64            `json:"spread" bson:"spread"`
	SpreadPercentage     float64            `json:"spreadPercentage" bson:"spreadPercentage"`
	SpreadExit           float64            `json:"spreadExit" bson:"spreadExit"`
	SpreadExitPercentage float64            `json:"spreadExitPercentage" bson:"spreadExitPercentage"`
	BuyFundingRate       float64            `json:"buyFundingRate" bson:"buyFundingRate"`
	SellFundingRate      float64            `json:"sellFundingRate" bson:"sellFundingRate"`
	NetFunding           float64            `json:"netFunding" bson:"netFunding"`
	AnnualizedROI        float64            `json:"annualizedROI" bson:"annualizedROI"`
	IsProfitable         bool               `json:"isProfitable" bson:"isProfitable"`
	VolumeBestBuy        float64            `json:"volume_best_buy" bson:"volume_best_buy"`
	VolumeBestSell       float64            `json:"volume_best_sell" bson:"volume_best_sell"`
	Volume24hBuy         float64            `json:"volume_24h_buy" bson:"volume_24h_buy"`
	Volume24hSell        float64            `json:"volume_24h_sell" bson:"volume_24h_sell"`
	Invertidas4h         int                `json:"invertidas_4h" bson:"-"`
	ExitSpreadHits4h     int                `json:"exit_spread_hits_4h" bson:"-"`
	InvertidasByHour        []int              `json:"invertidasByHour" bson:"-"`
	LastInvertidaAt         string             `json:"last_invertida_at" bson:"-"`
	LastInvertidaDurationSec int                `json:"last_invertida_duration_sec" bson:"-"`
	WindowStart          string             `json:"windowStart,omitempty" bson:"windowStart,omitempty"`
	WindowEnd            string             `json:"windowEnd,omitempty" bson:"windowEnd,omitempty"`
	EntryBestAt          string             `json:"entryBestAt,omitempty" bson:"entryBestAt,omitempty"`
	ExitBestAt           string             `json:"exitBestAt,omitempty" bson:"exitBestAt,omitempty"`
	UpdateCount          int                `json:"updateCount,omitempty" bson:"updateCount,omitempty"`
	CreatedAt            string             `json:"created_at" bson:"created_at"`
	TimeStamp            primitive.DateTime `json:"timestamp" bson:"timestamp"`
}

// GetTicker implementa a interface MonitorData para FutureFutureOperationEntity
func (f *FutureFutureOperationEntity) GetTicker() string {
	return f.Ticker
}

func NewFutureFutureOperationEntity(
	ticker string,
	buyExchange string,
	sellExchange string,
	buyFuturePrice float64,
	sellFuturePrice float64,
	entryBuyAsk float64,
	entrySellBid float64,
	exitBuyBid float64,
	exitSellAsk float64,
	spread float64,
	spreadPercentage float64,
	spreadExit float64,
	spreadExitPercentage float64,
	buyFundingRate float64,
	sellFundingRate float64,
	netFunding float64,
	annualizedROI float64,
	isProfitable bool,
	volumeBestBuy float64,
	volumeBestSell float64,
	volume24hBuy float64,
	volume24hSell float64,
) *FutureFutureOperationEntity {
	return &FutureFutureOperationEntity{
		Ticker:               ticker,
		BuyExchange:          buyExchange,
		SellExchange:         sellExchange,
		BuyFuturePrice:       buyFuturePrice,
		SellFuturePrice:      sellFuturePrice,
		EntryBuyAsk:          entryBuyAsk,
		EntrySellBid:         entrySellBid,
		ExitBuyBid:           exitBuyBid,
		ExitSellAsk:          exitSellAsk,
		Spread:               spread,
		SpreadPercentage:     spreadPercentage,
		SpreadExit:           spreadExit,
		SpreadExitPercentage: spreadExitPercentage,
		BuyFundingRate:       buyFundingRate,
		SellFundingRate:      sellFundingRate,
		NetFunding:           netFunding,
		AnnualizedROI:        annualizedROI,
		IsProfitable:         isProfitable,
		VolumeBestBuy:        volumeBestBuy,
		VolumeBestSell:       volumeBestSell,
		Volume24hBuy:         volume24hBuy,
		Volume24hSell:        volume24hSell,
		CreatedAt:            pkg.GetNowInSaoPaulo().Format(pkg.DEFAULT_DATE_TIME_FORMAT),
		TimeStamp:            primitive.NewDateTimeFromTime(pkg.GetNowInSaoPaulo()),
	}
}

func (e *OperationEntity) AddFeeInfo(buy, sell fee.FeeAssetInfo) {
	e.FeeDetails = FeeInfoEntity{
		Base:               e.Ticker,
		BuyMinWithdraw:     buy.MinWithdraw,
		BuyFee:             0.0,
		BuyWarningMessage:  buy.WarningMessage,
		BuyLinkFee:         buy.LinkFee,
		SellMinWithdraw:    sell.MinWithdraw,
		SellFee:            0.0,
		SellWarningMessage: sell.WarningMessage,
		SellLinkFee:        sell.LinkFee,
	}
}

func NewOperationEntity(
	message string,
	ticker string,
	bestBuyExchange string,
	bestSellExchange string,
	minPriceAsk float64,
	maxPriceBid float64,
	bestBuyExchangeLink string,
	bestSellExchangeLink string,
	volumeBestBuy float64,
	volumeBestSell float64,
	commonNetworks []string,
	profitPercentAskBid float64,
	feePrice float64,
	spreadExit float64,
	invertidas int,
) *OperationEntity {
	return &OperationEntity{
		HtmlMessage:          message,
		Ticker:               ticker,
		BestBuyExchangeName:  bestBuyExchange,
		BestSellExchangeName: bestSellExchange,
		MinPriceAsk:          minPriceAsk,
		MaxPriceBid:          maxPriceBid,
		BestBuyExchangeLink:  bestBuyExchangeLink,
		BestSellExchangeLink: bestSellExchangeLink,
		VolumeBestBuy:        volumeBestBuy,
		VolumeBestSell:       volumeBestSell,
		CommonNetworks:       commonNetworks,
		ProfitPercentAskBid:  profitPercentAskBid,
		SpreadExit:           spreadExit,
		Invertidas:           invertidas,
		FeePrice:             feePrice,
		CreatedAt:            pkg.GetNowInSaoPaulo().Format(pkg.DEFAULT_DATE_TIME_FORMAT),
		TimeStamp:            primitive.NewDateTimeFromTime(pkg.GetNowInSaoPaulo()),
	}
}

func NewFutureOperationEntity(
	symbol string,
	spotPrice float64,
	FuturePrice float64,
	entrySpotAsk float64,
	entryFutureBid float64,
	exitSpotBid float64,
	exitFutureAsk float64,
	spread float64,
	spreadPercentage float64,
	spreadExit float64,
	spreadExitPercentage float64,
	strategy string,
	fundingRate float64,
	exchange string,
	isProfitable bool,
	volume float64,
	annualizedROI float64,
	volumeBestBuy float64,
	volumeBestSell float64,
	volume24hBuy float64,
	volume24hSell float64,
) *FutureOperationEntity {
	return &FutureOperationEntity{
		Ticker:               symbol,
		SpotPrice:            spotPrice,
		FuturePrice:          FuturePrice,
		EntrySpotAsk:         entrySpotAsk,
		EntryFutureBid:       entryFutureBid,
		ExitSpotBid:          exitSpotBid,
		ExitFutureAsk:        exitFutureAsk,
		Spread:               spread,
		SpreadPercentage:     spreadPercentage,
		SpreadExit:           spreadExit,
		SpreadExitPercentage: spreadExitPercentage,
		Strategy:             strategy,
		FundingRate:          fundingRate,
		AnnualizedROI:        annualizedROI,
		Exchange:             exchange,
		IsProfitable:         isProfitable,
		Volume:               volume,
		VolumeBestBuy:        volumeBestBuy,
		VolumeBestSell:       volumeBestSell,
		Volume24hBuy:         volume24hBuy,
		Volume24hSell:        volume24hSell,
		CreatedAt:            pkg.GetNowInSaoPaulo().Format(pkg.DEFAULT_DATE_TIME_FORMAT),
		TimeStamp:            primitive.NewDateTimeFromTime(pkg.GetNowInSaoPaulo()),
	}
}
