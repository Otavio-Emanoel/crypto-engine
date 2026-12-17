package fee

import (
	"github.com/Otavio-Emanoel/crypto-engine/integrations"
	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"github.com/Otavio-Emanoel/crypto-engine/pkg/constants"
)

type IntegrationManuelFeeProvider struct{}

func bitgetFee(callbackResult func(exchange string, fees map[string]FeeAssetInfo)) {
	result, err := integrations.GetBitgetWithdrawFees()
	if err != nil {
		return
	}

	fees := make(map[string]FeeAssetInfo)
	for ticker, fee := range result {
		fees[ticker] = FeeAssetInfo{
			WithdrawFee:     pkg.ParseFloat64(fee.WithdrawFee),
			MinWithdraw:     pkg.ParseFloat64(fee.MinWithdrawAmount),
			WarningMessage:  "",
			DepositEnabled:  fee.DepositStatus,
			WithdrawEnabled: fee.WithdrawStatus,
		}
	}

	callbackResult(constants.BIDGET, fees)
}

func gateIoFee(callbackResult func(exchange string, fees map[string]FeeAssetInfo)) {
	result := integrations.GetGateIOWithdrawFees()

	fees := make(map[string]FeeAssetInfo)
	for ticker, fee := range result {
		fees[ticker] = FeeAssetInfo{
			WithdrawFee:     pkg.ParseFloat64(fee.WithdrawFee),
			MinWithdraw:     pkg.ParseFloat64(fee.MinWithdrawAmount),
			WarningMessage:  "A Gate.io não fornece uma API pública para consultar as taxas de saque, e essas taxas podem variar conforme o tipo de cadastro",
			LinkFee:         "https://www.gate.io/fee",
			DepositEnabled:  fee.DepositStatus,
			WithdrawEnabled: fee.WithdrawStatus,
		}
	}

	callbackResult(constants.GATE_IO, fees)
}

func kucoinFee(callbackResult func(exchange string, fees map[string]FeeAssetInfo)) {
	result := integrations.GetKuCoinWithdrawFees()

	fees := make(map[string]FeeAssetInfo)
	for ticker, fee := range result {
		fees[ticker] = FeeAssetInfo{
			WithdrawFee:     pkg.ParseFloat64(fee.WithdrawFee),
			MinWithdraw:     1.0,
			WarningMessage:  "A KuCoin não fornece uma API pública para consultar as taxas de saque",
			LinkFee:         "https://www.kucoin.com/pt/vip/privilege",
			DepositEnabled:  fee.DepositStatus,
			WithdrawEnabled: fee.WithdrawStatus,
		}
	}

	callbackResult(constants.KUCOIN, fees)
}

func mexcFee(callbackResult func(exchange string, fees map[string]FeeAssetInfo)) {
	integrations.InitMexcCapitalUpdater()
	result := integrations.GetMexcWithdrawFees()

	fees := make(map[string]FeeAssetInfo)
	for ticker, fee := range result {
		fees[ticker] = FeeAssetInfo{
			WithdrawFee:     pkg.ParseFloat64(fee.WithdrawFee),
			MinWithdraw:     pkg.ParseFloat64(fee.MinWithdrawAmount),
			DepositEnabled:  fee.DepositStatus,
			WithdrawEnabled: fee.WithdrawStatus,
			WarningMessage:  "",
		}
	}

	callbackResult(constants.MEXC, fees)
}

func bingxFee(callbackResult func(exchange string, fees map[string]FeeAssetInfo)) {
	result := integrations.GetBingXWithdrawFees()

	fees := make(map[string]FeeAssetInfo)
	for ticker, fee := range result {
		fees[ticker] = FeeAssetInfo{
			WithdrawFee:     pkg.ParseFloat64(fee.WithdrawFee),
			MinWithdraw:     pkg.ParseFloat64(fee.MinWithdrawAmount),
			DepositEnabled:  true,
			WithdrawEnabled: true,
		}
	}

	callbackResult(constants.BINGX, fees)
}

func (p *IntegrationManuelFeeProvider) AddWithdrawFees(callbackResult func(exchange string, fees map[string]FeeAssetInfo)) {
	go bitgetFee(callbackResult)
	go gateIoFee(callbackResult)
	go kucoinFee(callbackResult)
	go mexcFee(callbackResult)
	go bingxFee(callbackResult)
}
