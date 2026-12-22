package apply

import (
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/monetization/reconcile/reconciletest"
)

func TestManagedFields_coverDiscovery(t *testing.T) {
	reconciletest.AssertCovered(t, "OneTimeProduct", managedFields, map[string]string{
		"OneTimeProduct.packageName":         "identity: Required. Immutable; the parent app, carried by the request path",
		"OneTimeProduct.productId":           "identity: Required. Immutable; the reconciliation key itself",
		"OneTimeProduct.regionsVersion":      "Output only: server-stamped, sent as the request-level regionsVersion instead",
		"OneTimeProductPurchaseOption.state": "Output only: reconciled by planStates through purchaseOptions.batchUpdateStates, never a patch",
	})
}

func TestOfferManagedFields_coverDiscovery(t *testing.T) {
	reconciletest.AssertCovered(t, "OneTimeProductOffer", offerManagedFields, map[string]string{
		"OneTimeProductOffer.packageName":      "identity: Required. Immutable; the parent app, carried by the request path",
		"OneTimeProductOffer.productId":        "identity: Required. Immutable; the parent product, part of the offer key",
		"OneTimeProductOffer.purchaseOptionId": "identity: Required. Immutable; the parent purchase option, part of the offer key",
		"OneTimeProductOffer.offerId":          "identity: Required. Immutable; the offer key itself",
		"OneTimeProductOffer.regionsVersion":   "Output only: server-stamped, sent as the request-level regionsVersion instead",
		"OneTimeProductOffer.state":            "Output only: reconciled by planStates through the dedicated state verbs, never a patch",
	})
}
