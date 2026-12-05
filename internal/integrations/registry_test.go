package integrations

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDefaultCatalogueIncludesShopify(t *testing.T) {
	def, ok := FindConnector("shopify")
	if !ok {
		t.Fatal("expected shopify connector in catalogue")
	}
	if def.Category != "ecommerce" || def.Status != "available" {
		t.Fatalf("unexpected shopify metadata: %+v", def)
	}
}

func TestNormalizeBaseURL(t *testing.T) {
	got, err := NormalizeBaseURL("shopify", "mystore.myshopify.com/")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "https://mystore.myshopify.com" {
		t.Fatalf("got %q", got)
	}

	if _, err := NormalizeBaseURL("shopify", "http://mystore.myshopify.com"); err == nil {
		t.Fatal("expected error for non-HTTPS Shopify URL")
	}
	if _, err := NormalizeBaseURL("shopify", "https://user:pass@mystore.myshopify.com"); err == nil {
		t.Fatal("expected error for URL with embedded credentials")
	}
}

func TestShopifyTestAndSync(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Shopify-Access-Token") != "shpat_test_123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/admin/api/2025-01/shop.json":
			_, _ = w.Write([]byte(`{"shop":{"id":991,"name":"Acme Demo Store","myshopify_domain":"acme-demo.myshopify.com"}}`))
		case "/admin/api/2025-01/products.json":
			_, _ = w.Write([]byte(`{"products":[{"id":101,"title":"Wireless Earbuds","product_type":"Audio","status":"active","variants":[{"sku":"EAR-1","price":"79.00","inventory_quantity":14}]}]}`))
		case "/admin/api/2025-01/orders.json":
			_, _ = w.Write([]byte(`{"orders":[{"id":5001,"name":"#1001","total_price":"79.00","currency":"USD","financial_status":"paid","fulfillment_status":"fulfilled","customer":{"first_name":"Aarav","last_name":"Menon"},"line_items":[{"quantity":1,"title":"Wireless Earbuds"}],"fulfillments":[{"tracking_number":"TRK-99"}]}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	creds := Credentials{AccessToken: "shpat_test_123"}
	res, err := TestConnection(context.Background(), srv.Client(), "shopify", srv.URL, "2025-01", creds)
	if err != nil {
		t.Fatalf("TestConnection failed: %v", err)
	}
	if !res.Connected || res.ExternalAccountID != "acme-demo.myshopify.com" {
		t.Fatalf("unexpected TestResult: %+v", res)
	}

	products, orders, err := SyncConnector(context.Background(), srv.Client(), "shopify", srv.URL, "2025-01", creds)
	if err != nil {
		t.Fatalf("SyncConnector failed: %v", err)
	}
	if len(products) != 1 || products[0].SKU != "EAR-1" || products[0].InventoryQty != 14 {
		t.Fatalf("unexpected synced products: %+v", products)
	}
	if len(orders) != 1 || orders[0].OrderNumber != "1001" || orders[0].TrackingNumber != "TRK-99" {
		t.Fatalf("unexpected synced orders: %+v", orders)
	}
}
