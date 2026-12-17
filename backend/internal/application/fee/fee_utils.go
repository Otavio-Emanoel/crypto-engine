package fee

func GetFeeOrDefault(base string, data map[string]FeeAssetInfo) FeeAssetInfo {
	fee, exists := data[base]
	if !exists {
		return data["BTC"]
	}
	return fee
}
