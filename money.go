package funpay

// Money — сумма в младших единицах валюты.
// Minor равен числу сотых: 1 250,50 ₽ это Minor 125050 и Currency "RUB".
type Money struct {
	Minor    int64
	Currency string
}
