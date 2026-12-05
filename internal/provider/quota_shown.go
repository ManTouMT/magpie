package provider

import (
	"cmp"
	"slices"

	"github.com/yetone/magpie/internal/settings"
)

// What the app's Usage page hides from its Overview (onkashiko on X) is
// left out wherever an allowance is shown: the tray panel (page.js's
// panelPageCut), the menu bar's cells, tooltip and Windows' tray figure,
// and the TUI's Usage page. Only what is shown: routing, caps and counting
// keep every card.

// ShownQuotas is qs less the cards hidden (s.UsageCardsHidden) and the rows
// hidden (s.UsageWindowsHidden), as the Overview draws them.
func ShownQuotas(qs []SubscriptionQuota, s settings.Settings) []SubscriptionQuota {
	if qs == nil || len(s.UsageCardsHidden)+len(s.UsageWindowsHidden) == 0 {
		return qs
	}
	out := make([]SubscriptionQuota, 0, len(qs))
	for _, q := range qs {
		if QuotaCardHidden(q, s) {
			continue
		}
		out = append(out, QuotaRowsShown(q, s))
	}
	return out
}

// QuotaCardHidden is whether the Overview hides q's card.
// Matches the canonical key (stable q.Key when present) and, for settings
// saved before key-ID hiding, the legacy display-name key.
func QuotaCardHidden(q SubscriptionQuota, s settings.Settings) bool {
	if len(s.UsageCardsHidden) == 0 {
		return false
	}
	if slices.Contains(s.UsageCardsHidden, QuotaHideKey(q)) {
		return true
	}
	if legacy := quotaLegacyHideKey(q); legacy != "" && slices.Contains(s.UsageCardsHidden, legacy) {
		return true
	}
	return false
}

// QuotaRowsShown is q less the rows the Overview hides, by provider and the
// row's group (a pool's or family's name, else the window's), unless that
// would leave it with none.
func QuotaRowsShown(q SubscriptionQuota, s settings.Settings) SubscriptionQuota {
	if q.Error != "" || len(q.Windows) == 0 || len(s.UsageWindowsHidden) == 0 {
		return q
	}
	ws := slices.DeleteFunc(slices.Clone(q.Windows), func(w QuotaWindow) bool {
		return slices.Contains(s.UsageWindowsHidden, q.Provider+"|"+cmp.Or(w.Pool, w.Family, w.Name))
	})
	if len(ws) > 0 {
		q.Windows = ws
	}
	return q
}

// QuotaHideKey is how the app keeps a hidden card (cardHideKey in
// page.js): provider plus stable key fingerprint (q.Key) when it is a
// multi-key card, else q.User, then "|balance" for a balance alone, else
// "|plan".
func QuotaHideKey(q SubscriptionQuota) string {
	id := q.Provider
	if q.Key != "" {
		id += "|" + q.Key
	} else if q.User != "" {
		id += "|" + q.User
	}
	return id + quotaHideKind(q)
}

func quotaLegacyHideKey(q SubscriptionQuota) string {
	if q.Key == "" || q.User == "" || q.User == q.Key {
		return ""
	}
	return q.Provider + "|" + q.User + quotaHideKind(q)
}

func quotaHideKind(q SubscriptionQuota) string {
	if q.Balance != "" && len(q.Windows) == 0 && q.Plan == "" {
		return "|balance"
	}
	return "|plan"
}
