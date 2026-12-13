package cli

import (
	"encoding/json"
	"testing"

	"github.com/seletz/total-recall/internal/serve"
)

// TestServeTenantsEqualsTenantList (#556): /v1/tenants names the same
// tenants with the same sessions as tenant list on the demo archive, the
// configured hooli without a session too (sessions 0), and the same
// review and unassigned counts.
func TestServeTenantsEqualsTenantList(t *testing.T) {
	t.Parallel()
	e, db := tenantEnv(t)
	list := decode[TenantListJSON](t, e.mustRun(t, "--db", db, "tenant", "list", "--json"))
	code, body := apiGet(t, serveAPI(t, e, db), serve.TenantsPath)
	var got serve.Tenants
	if err := json.Unmarshal(body, &got); err != nil || code != 200 {
		t.Fatalf("tenants = %d %s", code, body)
	}
	if len(got.Tenants) != len(list.Tenants) {
		t.Fatalf("tenants = %+v, tenant list %+v", got.Tenants, list.Tenants)
	}
	hooli := false
	for i, tn := range list.Tenants {
		if got.Tenants[i] != (serve.Tenant{Name: tn.Name, Sessions: tn.Sessions}) {
			t.Errorf("tenant %d = %+v, tenant list %+v", i, got.Tenants[i], tn)
		}
		hooli = hooli || tn.Name == "hooli" && tn.Sessions == 0
	}
	if !hooli {
		t.Errorf("the demo config has no tenant hooli without sessions: %+v", list.Tenants)
	}
	if got.Review != list.Review || got.Unassigned != list.Unassigned {
		t.Errorf("review, unassigned = %d, %d, tenant list %d, %d", got.Review, got.Unassigned, list.Review, list.Unassigned)
	}
}
