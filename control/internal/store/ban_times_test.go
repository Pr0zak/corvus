package store

import (
	"context"
	"testing"
	"time"
)

// A ban's expiry given in a zone other than UTC is stored in UTC, so ActiveBans sees it
// expire at the right moment wherever the caller's clock is set.
func TestBanExpiryInOtherZones(t *testing.T) {
	for name, s := range map[string]*Store{"sqlite": openTest(t), "pg dialect": pgOverSQLite(t)} {
		ctx := context.Background()
		now := time.Now().UTC().Truncate(time.Second)
		west, east := time.FixedZone("UTC-6", -6*3600), time.FixedZone("UTC+6", 6*3600)
		active := now.Add(time.Hour).In(west)   // as text, earlier than now in UTC
		expired := now.Add(-time.Hour).In(east) // as text, later than now in UTC
		if err := s.UpsertBan(ctx, &IPBan{IP: "192.0.2.10", Reason: "test", Source: "manual", Offenses: 1, ExpiresAt: &active}); err != nil {
			t.Fatal(err)
		}
		if err := s.UpsertBan(ctx, &IPBan{IP: "192.0.2.11", Reason: "test", Source: "manual", Offenses: 1, ExpiresAt: &expired}); err != nil {
			t.Fatal(err)
		}
		bans, err := s.ActiveBans(ctx, now)
		if err != nil {
			t.Fatal(err)
		}
		if len(bans) != 1 || bans[0].IP != "192.0.2.10" || !bans[0].ExpiresAt.Equal(active) {
			t.Fatalf("%s: active bans %+v, want only 192.0.2.10 until %v", name, bans, active)
		}
	}
}
