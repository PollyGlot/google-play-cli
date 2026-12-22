package apply

import (
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/monetization/reconcile/reconciletest"
)

func TestManagedFields_coverDiscovery(t *testing.T) {
	reconciletest.AssertCovered(t, "Subscription", managedFields, map[string]string{
		"Subscription.packageName": "identity: Immutable; the parent app, carried by the request path",
		"Subscription.productId":   "identity: Immutable; the reconciliation key itself",
		"Subscription.archived":    "Output only and deprecated: Google no longer supports archiving",
		"BasePlan.state":           "Output only: reconciled by planStates through activate/deactivate, never a patch",
	})
}

func TestOfferManagedFields_coverDiscovery(t *testing.T) {
	reconciletest.AssertCovered(t, "SubscriptionOffer", offerManagedFields, map[string]string{
		"SubscriptionOffer.packageName": "identity: Required. Immutable; the parent app, carried by the request path",
		"SubscriptionOffer.productId":   "identity: Required. Immutable; the parent subscription, part of the offer key",
		"SubscriptionOffer.basePlanId":  "identity: Required. Immutable; the parent base plan, part of the offer key",
		"SubscriptionOffer.offerId":     "identity: Required. Immutable; the offer key itself",
		"SubscriptionOffer.state":       "Output only: reconciled by planStates through activate/deactivate, never a patch",
	})
}
