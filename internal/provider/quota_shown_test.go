package provider

import (
	"testing"

	"github.com/yetone/magpie/internal/settings"
)

func TestQuotaHideKeyUsesStableKeyID(t *testing.T) {
	one := SubscriptionQuota{Provider: "relay", Key: "be110001", User: "Main", Balance: "$2.00"}
	two := SubscriptionQuota{Provider: "relay", Key: "be110002", User: "Backup", Balance: "$0.50"}

	s := settings.Settings{UsageCardsHidden: []string{QuotaHideKey(two)}}
	if QuotaHideKey(two) != "relay|be110002|balance" {
		t.Fatalf("QuotaHideKey(two) = %q, want relay|be110002|balance", QuotaHideKey(two))
	}
	if QuotaCardHidden(one, s) || !QuotaCardHidden(two, s) {
		t.Fatalf("initial hidden state mismatch: one=%v two=%v", QuotaCardHidden(one, s), QuotaCardHidden(two, s))
	}

	// Renaming the key changes User, but Key stays stable so the card stays hidden.
	two.User = "Build"
	if !QuotaCardHidden(two, s) {
		t.Fatalf("renamed key card should stay hidden")
	}

	// Duplicate display names still hide only the selected key.
	two.User = "Main"
	if QuotaCardHidden(one, s) || !QuotaCardHidden(two, s) {
		t.Fatalf("duplicate display names should not collide: one=%v two=%v", QuotaCardHidden(one, s), QuotaCardHidden(two, s))
	}

	// Legacy display-name entries saved before key-ID hiding still match.
	legacy := settings.Settings{UsageCardsHidden: []string{"relay|Backup|balance"}}
	two.User = "Backup"
	if !QuotaCardHidden(two, legacy) {
		t.Fatalf("legacy display-name entry should still hide card")
	}
}
