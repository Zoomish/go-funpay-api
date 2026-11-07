package funpay_test

import (
	"fmt"

	"github.com/Zoomish/go-funpay-api"
)

func ExampleNew() {
	c, err := funpay.New(funpay.Options{
		GoldenKey: "golden-key",
		UserAgent: "MyService/1.0",
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(c != nil)
	// Output:
	// true
}
