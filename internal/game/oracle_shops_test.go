package game

// Oracle of the shop price: the client's ShoppingCommand
// (controller/command/shop/shoppingcommand.lua) computes the price it
// deducts itself:
//
//	price = resource_num × amount
//	General shop: price = math.ceil(discount / 100 × price)
//	with discount in its discount_time: price = price × ((100 − discount) / 100)
//
// in Lua numbers (double). The engine computes it in integers. With today's
// data they give the same; the oracle walks each row with the General
// shop's discounts that exist in the data and from 1 to 20 units, so a new
// table with a discount that rounds differently makes it fail.

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"testing"
	"time"
)

// priceClient is ShoppingCommand's computation in double; ok is false if the
// result is not an integer (the client would end up with a price with
// decimals the engine cannot match).
func priceClient(resourceNum, amount float64, street bool, discountStreet float64, discountRow float64) (float64, bool) {
	price := resourceNum * amount
	if street {
		price = math.Ceil(discountStreet / 100 * price)
	}
	if discountRow != 0 {
		price = price * ((100 - discountRow) / 100)
	}
	return price, price == math.Trunc(price)
}

// discountsOfStreet are the discounts the General shop uses in the data: the
// base assortment and the type 27 activities, plus 100 (no discount).
func discountsOfStreet() []uint32 {
	ds := []uint32{100}
	add := func(d uint32) {
		if !slices.Contains(ds, d) {
			ds = append(ds, d)
		}
	}
	for _, g := range shopStreetGoods {
		add(g[1])
	}
	for _, config := range activityConfigs {
		if config.Type != activityTypeStreetGoods {
			continue
		}
		var rows [][]uint32
		if json.Unmarshal(config.ConfigData, &rows) == nil {
			for _, row := range rows {
				if len(row) >= 2 {
					add(row[1])
				}
			}
		}
	}
	slices.Sort(ds)
	return ds
}

// TestOracle_Shops_Price: the engine's price is the client's on each
// shop_template row (with its discount inside discount_time) and, in the
// General shop, with each discount of the data.
func TestOracle_Shops_Price(t *testing.T) {
	client := tableClient(t, "shop_template")
	street := discountsOfStreet()
	t.Logf("the General shop's discounts in the data: %v", street)
	cases := 0
	var failures []string
	for id, theRow := range client {
		row, _ := theRow.(map[string]any)
		n, err := strconv.ParseUint(id, 10, 32)
		if err != nil || row == nil {
			continue
		}
		goods, ok := shopTemplate[uint32(n)]
		if !ok {
			failures = append(failures, fmt.Sprintf("%s: not in the engine", id))
			continue
		}
		resourceNum, _ := row["resource_num"].(float64)
		if resourceNum < 0 {
			continue // the prices the client computes by level (oil, upgrades)
		}
		discountRow, _ := row["discount"].(float64)
		// a moment inside discount_time, if the row has a discount
		now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		if discountRow != 0 && !goods.discountTime.Always && !goods.discountTime.Start.IsZero() {
			now = goods.discountTime.Start.Add(time.Minute)
		}
		if discountRow != 0 && !goods.discountTime.Open(now) {
			discountRow = 0 // outside its window, the client does not apply it either
		}
		isStreet := row["genre"] == genreShoppingStreet
		discounts := []uint32{100}
		if isStreet {
			discounts = street
		}
		for _, d := range discounts {
			for amount := uint32(1); amount <= 20; amount++ {
				cases++
				expected, whole := priceClient(resourceNum, float64(amount), isStreet, float64(d), discountRow)
				engine, ok := goods.price(amount, d, now)
				if !ok || !whole || float64(engine) != expected {
					failures = append(failures, fmt.Sprintf("%s ×%d (street %d %%, row %v %%): engine %d, client %v", id, amount, d, discountRow, engine, expected))
					break
				}
			}
		}
	}
	slices.Sort(failures)
	if len(failures) > 0 {
		t.Errorf("%d differences in %d cases; the first:\n%s", len(failures), cases, firstOnes(failures, 10))
	}
	t.Logf("%d cases", cases)
}

// TestOracle_Shops_RoundingOfStreet: the General shop's discount rounds like
// the client, math.ceil(discount / 100 × price) in double, with any discount
// from 1 to 100 and prices from 1 to 3000 (not only today's data's). In
// double some computations give barely more than the integer (55 % of 100
// gives 55.00000000000001): the client charges 56 and the engine has to
// charge the same.
func TestOracle_Shops_RoundingOfStreet(t *testing.T) {
	goods := shopGoods{shopConfig: shopConfig{Genre: genreShoppingStreet}}
	var failures []string
	for d := uint32(1); d <= 100; d++ {
		for p := int64(1); p <= 3000; p++ {
			goods.ResourceNum = p
			engine, _ := goods.price(1, d, time.Time{})
			if client := math.Ceil(float64(d) / 100 * float64(p)); float64(engine) != client {
				failures = append(failures, fmt.Sprintf("%d %% of %d: engine %d, client %v", d, p, engine, client))
			}
		}
	}
	if len(failures) > 0 {
		t.Errorf("%d differences; the first:\n%s", len(failures), firstOnes(failures, 10))
	}
}
