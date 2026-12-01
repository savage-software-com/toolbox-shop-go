package shop_test

import (
	"context"
	"errors"
	"fmt"

	shop "github.com/savage-software-com/toolbox-shop-go"
	"github.com/savage-software-com/toolbox-shop-go/shoptest"
)

// A storefront shows what the channel sells, with the price of a year.
func Example() {
	srv := shoptest.New() // in a storefront: shop.New(os.Getenv("SHOP_SECRET_KEY"))
	defer srv.Close()

	client := srv.Client()

	offers, err := client.Offers(shop.WithLanguage(context.Background(), "en"))
	if err != nil {
		panic(err)
	}

	for _, o := range offers.Offers {
		if p, ok := o.PriceFor(shop.Year); ok && p.Cents > 0 {
			fmt.Printf("%s: € %d a year without VAT\n", o.Name, p.Cents/100)
		}
	}

	// Output:
	// Toolbox · ZZP: € 390 a year without VAT
	// Toolbox · Small team: € 1490 a year without VAT
	// Toolbox · Business: € 3490 a year without VAT
}

// An order sends the customer to the provider's payment page; the
// thank-you page asks how the order stands.
func ExampleClient_CreateOrder() {
	srv := shoptest.New()
	defer srv.Close()

	client := srv.Client()
	ctx := context.Background()

	started, err := client.CreateOrder(ctx, shop.OrderInput{
		Product: "toolbox-small", Term: shop.Year, Company: "Bakkerij Mol", Registration: "12345678",
		Country: "NL", ContactName: "Lars Mol", Email: "lars@bakkerij.test", AcceptTerms: true,
	})

	var refused *shop.Error
	if errors.As(err, &refused) && refused.Code == shop.CodeInvalid {
		fmt.Println("show what is wrong per field:", refused.Fields)

		return
	}

	if err != nil {
		panic(err)
	}

	fmt.Println(started.Next) // redirect to started.URL

	srv.Pay(started.Order) // in a test: the provider's payment

	state, _ := client.Order(ctx, started.Order)
	fmt.Println(state.Paid, state.Status)
	// Output:
	// pay
	// true active
}
