package subscriptions

import (
	"reflect"
	"testing"
)

func TestBasePlanScope_hasNoOfferID(t *testing.T) {
	got := basePlanScope("com.example", "sub", "bp")
	want := map[string]string{"packageName": "com.example", "productId": "sub", "basePlanId": "bp"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("basePlanScope = %v, want %v", got, want)
	}
	if _, ok := got["offerId"]; ok {
		t.Fatalf("basePlanScope carries offerId: %v", got)
	}
}

func TestOfferScope_addsOfferID(t *testing.T) {
	got := offerScope("com.example", "sub", "bp", "off")
	want := map[string]string{"packageName": "com.example", "productId": "sub", "basePlanId": "bp", "offerId": "off"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("offerScope = %v, want %v", got, want)
	}
}
