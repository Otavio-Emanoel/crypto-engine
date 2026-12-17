package fee

import "sync"

type FeeAssetInfo struct {
	WithdrawFee     float64
	MinWithdraw     float64
	WarningMessage  string
	LinkFee         string
	DepositEnabled  bool
	WithdrawEnabled bool
}

type ExchageWithFees struct {
	Exchange string
	Fees     map[string]FeeAssetInfo
}

type FeeManager struct {
	fees         []ExchageWithFees
	deepCopyFees []ExchageWithFees
	mu           sync.RWMutex
	provider     FeeProvider
}

type FeeProvider interface {
	AddWithdrawFees(callbackResult func(exchange string, fees map[string]FeeAssetInfo))
}
