package fee

import (
	"slices"

	"maps"

	"github.com/Otavio-Emanoel/crypto-engine/pkg"
)

func deepCopyFees(original map[string]FeeAssetInfo) map[string]FeeAssetInfo {
	copied := make(map[string]FeeAssetInfo, len(original))
	maps.Copy(copied, original)
	return copied
}

func NewFeeManager() *FeeManager {
	return &FeeManager{
		fees:         []ExchageWithFees{},
		deepCopyFees: []ExchageWithFees{},
		provider:     &IntegrationManuelFeeProvider{},
	}
}

func (fm *FeeManager) AddExchangeWithFees(exchange string, fees map[string]FeeAssetInfo) {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	pkg.LogI("Adding fees for exchange %s", exchange)
	for i, existingExchange := range fm.fees {
		if existingExchange.Exchange == exchange {
			fm.fees = slices.Delete(fm.fees, i, i+1)
			break
		}
	}

	fm.fees = append(fm.fees, ExchageWithFees{
		Exchange: exchange,
		Fees:     fees,
	})
}

func (fm *FeeManager) GetFeeInfo(exchange, coin string) (*FeeAssetInfo, bool) {
	for _, existingExchange := range fm.fees {
		if existingExchange.Exchange == exchange {
			feeInfo, exists := existingExchange.Fees[coin]
			return &feeInfo, exists
		}
	}

	return nil, false
}

func (fm *FeeManager) deepCopy() {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	fm.deepCopyFees = make([]ExchageWithFees, len(fm.fees))
	for i, existingExchange := range fm.fees {
		fm.deepCopyFees[i] = ExchageWithFees{
			Exchange: existingExchange.Exchange,
			Fees:     deepCopyFees(existingExchange.Fees),
		}
	}

	pkg.LogI("Deep copy of fees created")
}

func (fm *FeeManager) GetDeepCopyExchangeFee(exchange string) map[string]FeeAssetInfo {
	if len(fm.deepCopyFees) == 0 {
		fm.deepCopy()
	}

	for _, existingExchange := range fm.deepCopyFees {
		if existingExchange.Exchange == exchange {
			return existingExchange.Fees
		}
	}

	return nil
}

func (fm *FeeManager) UpdateFees() {
	fm.deepCopyFees = make([]ExchageWithFees, 0)
	fm.provider.AddWithdrawFees(fm.AddExchangeWithFees)
}
