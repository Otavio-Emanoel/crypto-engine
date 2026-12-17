package pkg

var (
	CapitalizationThreshold = 202500.00
	counter                 = 0
)

const (
	QTD_MIN     = 5
	COUNTER_MAX = 30
)

func oneQuarterOfCapitalizationThreshold() float64 {
	return CapitalizationThreshold / 4
}

func haldOfCapitalizationThreshold() float64 {
	return CapitalizationThreshold / 2
}

func subtractFlow(qtd int) {
	counter++

	if counter > COUNTER_MAX && qtd < QTD_MIN {
		counter = 0
		CapitalizationThreshold = haldOfCapitalizationThreshold()
		LogI("Capitalization Threshold updated to: %f", CapitalizationThreshold)
	}
}

func sumFlow(qtd int) {
	counter++

	if counter > COUNTER_MAX && qtd > QTD_MIN {
		counter = 0
		CapitalizationThreshold = CapitalizationThreshold + oneQuarterOfCapitalizationThreshold()
		LogI("Capitalization Threshold updated to: %f", CapitalizationThreshold)
	}
}

func ManageCapitalizationTreshhold(qtd int) {
	if qtd < QTD_MIN {
		subtractFlow(qtd)
		return
	}

	sumFlow(qtd)
}

func GetCapitalizationThreshold() float64 {
	return CapitalizationThreshold
}
