package server_test

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"

	"escrow-marketplace/api/internal/db"
)

func TestAdminDashboard(t *testing.T) {
	f := setupLedger(t) // 10% fee, payouts to a fake provider
	done := f.completedOrder(500000)
	f.order(200000) // left unpaid
	code, body := f.withdraw(100000)
	expect(t, "withdraw", code, http.StatusCreated, body)
	f.fake.set("disb-1", "FAILED", "INVALID_DESTINATION")
	f.webhook(callbackToken, map[string]any{"id": "disb-1"})
	code, body = f.call(f.buyer, "POST", "/api/v1/orders/"+done+"/messages", map[string]any{"body": "Thanks!"})
	expect(t, "message", code, http.StatusCreated, body)

	code, body = f.call(f.admin, "GET", "/api/v1/admin/overview", nil)
	expect(t, "overview", code, http.StatusOK, body)
	if body["gmv"] != float64(500000) || body["balanced"] != true {
		t.Fatalf("overview: %v", body)
	}
	if a := body["attention"].(map[string]any); a["payouts_failed"] != float64(1) || a["refunds_required"] != float64(0) {
		t.Fatalf("attention: %v", a)
	}
	accounts := map[string]float64{}
	for _, a := range body["accounts"].([]any) {
		a := a.(map[string]any)
		accounts[a["code"].(string)] = a["balance"].(float64)
	}
	if accounts["platform:fees"] != 50000 || accounts["sellers (all)"] != 450000 || accounts["platform:cash"] != 500000 {
		t.Fatalf("accounts: %v", accounts)
	}

	code, body = f.call(f.admin, "GET", "/api/v1/admin/orders?status=pending_payment", nil)
	expect(t, "orders", code, http.StatusOK, body)
	if items := body["items"].([]any); len(items) != 1 || items[0].(map[string]any)["buyer_email"] != "buyer@test.dev" {
		t.Fatalf("pending orders: %v", items)
	}
	code, body = f.call(f.admin, "GET", "/api/v1/admin/orders?status=nonsense", nil)
	expect(t, "bad filter", code, http.StatusBadRequest, body)

	code, body = f.call(f.admin, "GET", "/api/v1/admin/orders/"+done, nil)
	expect(t, "order detail", code, http.StatusOK, body)
	if len(body["events"].([]any)) != 5 || body["messages"].([]any)[0].(map[string]any)["body"] != "Thanks!" {
		t.Fatalf("detail: %v", body)
	}

	code, body = f.call(f.admin, "GET", "/api/v1/admin/payouts?status=failed", nil)
	expect(t, "payouts", code, http.StatusOK, body)
	p := body["items"].([]any)[0].(map[string]any)
	if p["account_number"] != "••••7890" || p["failure_code"] != "INVALID_DESTINATION" || p["seller_email"] != "seller@test.dev" {
		t.Fatalf("payout: %v", p)
	}
	code, body = f.call(f.admin, "GET", "/api/v1/admin/payments", nil)
	expect(t, "payments", code, http.StatusOK, body)

	for _, c := range []client{f.buyer, f.seller} {
		code, body = f.call(c, "GET", "/api/v1/admin/overview", nil)
		expect(t, "non-admin overview", code, http.StatusForbidden, body)
	}
}

func TestPromoteAdminCommand(t *testing.T) {
	fresh(t)
	signUp(t, "boss@test.dev", "buyer")
	url := os.Getenv("TEST_DATABASE_URL")
	run := func(args ...string) (string, error) {
		cmd := exec.Command("go", append([]string{"run", "../../cmd/api"}, args...)...)
		cmd.Env = append(cmd.Environ(), "DATABASE_URL="+url)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := run("promote-admin", "BOSS@test.dev"); err != nil {
		t.Fatalf("promote: %v\n%s", err, out)
	}
	u, err := db.New(pool).GetUserByEmail(context.Background(), "boss@test.dev")
	if err != nil || u.Role != "admin" {
		t.Fatalf("role %q, err %v", u.Role, err)
	}
	if out, err := run("promote-admin", "ghost@test.dev"); err == nil || !strings.Contains(out, "no user with email") {
		t.Fatalf("unknown email: %v\n%s", err, out)
	}
}
