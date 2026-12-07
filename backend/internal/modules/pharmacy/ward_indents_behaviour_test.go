package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

const wardIndentRequester = "user-ward-requester"

type wardIndentRaise struct {
	id, department string
	lines          map[string]int
}

// raiseWardIndent inserts an indent under the same requester frame the handler sets after Staff, IAM and Organization checks.
func raiseWardIndent(t *testing.T, w saleWorld, d ward, s stay, lines map[string]int) (wardIndentRaise, error) {
	t.Helper()
	in := wardIndentRaise{id: uuid.Must(uuid.NewV7()).String(), department: uuid.Must(uuid.NewV7()).String(), lines: lines}
	assignment := map[string]any{"AssignmentID": uuid.NewString(), "ScopeKind": "department", "DepartmentID": in.department, "Version": 1, "ScopeEpoch": 1, "MembershipEpoch": 1}
	basis, err := json.Marshal(map[string]any{"operation": assignment, "source": assignment, "department_path": []string{in.department},
		"actor": map[string]any{"StaffID": uuid.NewString(), "LinkID": uuid.NewString(), "LinkVersion": 2, "GenerationID": uuid.Must(uuid.NewV7()).String(), "EmploymentEpoch": 1}})
	require.NoError(t, err)
	return in, w.db.WithTenant(tenantdb.WithActor(t.Context(), wardIndentRequester), testutil.TenantA, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.pharmacy_indent_outlet',?,true),set_config('app.pharmacy_indent_hospital',?,true),set_config('app.pharmacy_indent_department',?,true),
 set_config('app.pharmacy_indent_subject',?,true),set_config('app.pharmacy_indent_permission','pharmacy.indent.raise',true),set_config('app.pharmacy_indent_basis',?,true)`,
			pharmaOutlet, d.hospital, in.department, wardIndentRequester, string(basis)).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO pharmacy_ward_indents(tenant_id,outlet_id,id,hospital_id,department_id,kind,occupancy_id,admission_id,patient_id,ward_code,room_code,bed_code,
 hospital_name,department_name,line_count,status,version,intent_sha256,actor_subject,staff_id,link_id,link_version,generation_id,employment_epoch,authority_basis)
 SELECT ?,?,?,?,?,'patient',o.occupancy_id,o.admission_id,o.patient_id,o.ward_code,o.room_code,o.bed_code,'TEST Hospital','TEST Ward',?,'open',1,repeat('a',64),?,
 (b->'actor'->>'StaffID')::uuid,(b->'actor'->>'LinkID')::uuid,2,(b->'actor'->>'GenerationID')::uuid,1,b
 FROM pharmacy_bed_occupancies o,(SELECT ?::jsonb b)x WHERE o.tenant_id=? AND o.occupancy_id=?`,
			testutil.TenantA, pharmaOutlet, in.id, d.hospital, in.department, len(lines), wardIndentRequester, string(basis), testutil.TenantA, s.occupancy).Error; err != nil {
			return err
		}
		n := 0
		for product, units := range lines {
			n++
			if err := tx.Exec(`INSERT INTO pharmacy_ward_indent_lines(tenant_id,outlet_id,indent_id,line_number,hospital_id,department_id,product_id,requested_units)VALUES(?,?,?,?,?,?,?,?)`,
				testutil.TenantA, pharmaOutlet, in.id, n, d.hospital, in.department, product, units).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func issueBody(product, occupancy, indent string, units int) string {
	return fmt.Sprintf(`{"lines":[{"product_id":%q,"quantity_units":%d}],"tenders":[{"kind":"admission_account","amount_minor":%d}],"admission":{"occupancy_id":%q},"ward_indent_id":%q}`,
		product, units, 1250*units, occupancy, indent)
}

func wardIndentState(t *testing.T, w saleWorld, indent string) (status string, issued int) {
	t.Helper()
	res := do(w.r, "GET", licencePath("/ward-indents/"+indent), "pharmacist", "")
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var out struct {
		Status string
		Lines  []struct {
			IssuedUnits int `json:"issued_units"`
		}
	}
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &out))
	for _, l := range out.Lines {
		issued += l.IssuedUnits
	}
	return out.Status, issued
}

func TestWardIndentIssuesPartiallyToClosureAndRefusesOverIssue(t *testing.T) {
	w := newSaleWorld(t, true)
	p := w.product(t, "TEST-IND-1", "none")
	w.shelve(t, p, "2028-06-30", 12500, 30)
	d := newWard(t, w)
	d.verify()
	s := d.admit("R-1", "A-1")

	indent, err := raiseWardIndent(t, w, d, s, map[string]int{p: 5})
	require.NoError(t, err)

	issue := func(units int) (int, string) {
		res := do(w.r, "PUT", salePath("/"+uuid.Must(uuid.NewV7()).String()), "pharmacist", issueBody(p, s.occupancy, indent.id, units))
		return res.Code, res.Body.String()
	}

	code, out := issue(2)
	require.Equal(t, http.StatusCreated, code, out)
	status, issued := wardIndentState(t, w, indent.id)
	require.Equal(t, "open", status)
	require.Equal(t, 2, issued)

	code, out = issue(4)
	require.Equal(t, http.StatusConflict, code, out)
	require.Contains(t, out, "more than the indent still needs")
	_, issued = wardIndentState(t, w, indent.id)
	require.Equal(t, 2, issued, "a refused issue leaves the balance untouched")

	replayID := uuid.Must(uuid.NewV7()).String()
	body := issueBody(p, s.occupancy, indent.id, 1)
	require.Equal(t, http.StatusCreated, do(w.r, "PUT", salePath("/"+replayID), "pharmacist", body).Code)
	require.Equal(t, http.StatusOK, do(w.r, "PUT", salePath("/"+replayID), "pharmacist", body).Code, "a replayed issue id returns the first result")
	_, issued = wardIndentState(t, w, indent.id)
	require.Equal(t, 3, issued, "a replay posts one sale")

	reasonless := do(w.r, "PUT", licencePath("/ward-indents/"+indent.id+"/closure"), "pharmacist", `{}`)
	require.Equal(t, http.StatusBadRequest, reasonless.Code, "units are outstanding, so closing needs a reason")
	require.Contains(t, reasonless.Body.String(), "reason_required")

	code, out = issue(2)
	require.Equal(t, http.StatusCreated, code, out)
	status, issued = wardIndentState(t, w, indent.id)
	require.Equal(t, 5, issued)
	require.Equal(t, "closed", status, "the final issue closes the indent atomically")
	withReason := do(w.r, "PUT", licencePath("/ward-indents/"+indent.id+"/closure"), "pharmacist", `{"reason":"TEST not needed"}`)
	require.Equal(t, http.StatusOK, withReason.Code, "an already closed indent returns its immutable receipt")
	require.Contains(t, withReason.Body.String(), `"close_reason":null`, "replay cannot rewrite automatic closure as a short supply")
	closed := do(w.r, "PUT", licencePath("/ward-indents/"+indent.id+"/closure"), "pharmacist", `{}`)
	require.Equal(t, http.StatusOK, closed.Code, closed.Body.String())
	status, _ = wardIndentState(t, w, indent.id)
	require.Equal(t, "closed", status)

	code, out = issue(1)
	require.Equal(t, http.StatusConflict, code, out)
	require.Contains(t, out, "no longer open", "a closed indent issues nothing more")
}

func TestWardIndentTriggersRefuseWhatTheHandlerWouldNot(t *testing.T) {
	w := newSaleWorld(t, true)
	p := w.product(t, "TEST-IND-2", "none")
	other := w.product(t, "TEST-IND-3", "none")
	w.shelve(t, p, "2028-06-30", 12500, 30)
	w.shelve(t, other, "2028-06-30", 12500, 30)
	d := newWard(t, w)
	d.verify()
	s := d.admit("R-1", "A-1")

	indent, err := raiseWardIndent(t, w, d, s, map[string]int{p: 3})
	require.NoError(t, err)

	t.Run("a product not on the indent cannot be issued", func(t *testing.T) {
		res := do(w.r, "PUT", salePath("/"+uuid.Must(uuid.NewV7()).String()), "pharmacist", issueBody(other, s.occupancy, indent.id, 1))
		require.Equal(t, http.StatusConflict, res.Code, res.Body.String())
		require.Contains(t, res.Body.String(), "only the products on the indent")
	})
	t.Run("an issue is never a cash sale", func(t *testing.T) {
		cash := strings.Replace(issueBody(p, s.occupancy, indent.id, 1), `"admission_account"`, `"cash"`, 1)
		require.Equal(t, http.StatusBadRequest, do(w.r, "PUT", salePath("/"+uuid.Must(uuid.NewV7()).String()), "pharmacist", cash).Code)
	})
	t.Run("lines are fixed once raised", func(t *testing.T) {
		err := catalogueTx(t, w.db, func(tx *gorm.DB) error {
			return tx.Exec(`UPDATE pharmacy_ward_indent_lines SET requested_units=requested_units+1 WHERE indent_id=?`, indent.id).Error
		})
		require.Error(t, err)
		err = w.db.WithTenant(tenantdb.WithActor(t.Context(), wardIndentRequester), testutil.TenantA, func(tx *gorm.DB) error {
			return tx.Exec(`INSERT INTO pharmacy_ward_indent_lines(tenant_id,outlet_id,indent_id,line_number,hospital_id,department_id,product_id,requested_units)VALUES(?,?,?,2,?,?,?,1)`,
				testutil.TenantA, pharmaOutlet, indent.id, d.hospital, indent.department, other).Error
		})
		require.Error(t, err, "a line cannot be added after the raise")
	})
	t.Run("an ended stay refuses the raise", func(t *testing.T) {
		gone := d.admit("R-2", "B-1")
		d.end(gone)
		_, err := raiseWardIndent(t, w, d, gone, map[string]int{p: 1})
		require.ErrorContains(t, err, "the stay is not open")
	})
	t.Run("an unverified hospital refuses the raise", func(t *testing.T) {
		stranger := newWard(t, w)
		away := stranger.admit("R-3", "C-1")
		_, err := raiseWardIndent(t, w, stranger, away, map[string]int{p: 1})
		require.ErrorContains(t, err, "the hospital has not verified this pharmacy")
	})
	t.Run("an issued indent cannot be cancelled", func(t *testing.T) {
		require.Equal(t, http.StatusCreated, do(w.r, "PUT", salePath("/"+uuid.Must(uuid.NewV7()).String()), "pharmacist", issueBody(p, s.occupancy, indent.id, 1)).Code)
		err := w.db.WithTenant(tenantdb.WithActor(t.Context(), wardIndentRequester), testutil.TenantA, func(tx *gorm.DB) error {
			if err := tx.Exec(`SELECT set_config('app.pharmacy_indent_outlet',?,true),set_config('app.pharmacy_indent_hospital',?,true),set_config('app.pharmacy_indent_department',?,true),
 set_config('app.pharmacy_indent_subject',?,true),set_config('app.pharmacy_indent_permission','pharmacy.indent.raise',true)`, pharmaOutlet, d.hospital, indent.department, wardIndentRequester).Error; err != nil {
				return err
			}
			return tx.Exec(`UPDATE pharmacy_ward_indents SET status='cancelled',version=2,closed_by=? WHERE id=?`, wardIndentRequester, indent.id).Error
		})
		require.ErrorContains(t, err, "an issued ward indent cannot be cancelled")
	})
}

func TestWardIndentRequesterFrameSeesOnlyItsDepartment(t *testing.T) {
	w := newSaleWorld(t, true)
	p := w.product(t, "TEST-IND-4", "none")
	w.shelve(t, p, "2028-06-30", 12500, 30)
	d := newWard(t, w)
	d.verify()
	mine, err := raiseWardIndent(t, w, d, d.admit("R-1", "A-1"), map[string]int{p: 2})
	require.NoError(t, err)
	_, err = raiseWardIndent(t, w, d, d.admit("R-2", "A-2"), map[string]int{p: 2})
	require.NoError(t, err)

	count := func(actor, subject, department, permission string) int {
		var n int
		require.NoError(t, w.db.WithTenant(tenantdb.WithActor(t.Context(), actor), testutil.TenantA, func(tx *gorm.DB) error {
			if err := tx.Exec(`SELECT set_config('app.pharmacy_indent_outlet',?,true),set_config('app.pharmacy_indent_hospital',?,true),set_config('app.pharmacy_indent_department',?,true),
 set_config('app.pharmacy_indent_subject',?,true),set_config('app.pharmacy_indent_permission',?,true)`, pharmaOutlet, d.hospital, department, subject, permission).Error; err != nil {
				return err
			}
			return tx.Raw(`SELECT count(*) FROM pharmacy_ward_indents`).Scan(&n).Error
		}))
		return n
	}
	require.Equal(t, 1, count(wardIndentRequester, wardIndentRequester, mine.department, "pharmacy.indent.read"), "the frame admits its own department's indents")
	require.Equal(t, 0, count(wardIndentRequester, wardIndentRequester, uuid.Must(uuid.NewV7()).String(), "pharmacy.indent.read"), "another department's indents are invisible")
	require.Equal(t, 0, count(wardIndentRequester, "someone-else", mine.department, "pharmacy.indent.read"), "a frame naming another subject than the caller opens nothing")
	require.Equal(t, 0, count(wardIndentRequester, wardIndentRequester, mine.department, "pharmacy.catalogue.read"), "a permission other than the indent ones opens nothing")
}

func TestWardIndentReturnKeepsIssueHistoryAndQuarantinesUnits(t *testing.T) {
	w := newSaleWorld(t, true)
	product := w.product(t, "TEST-IND-RETURN", "none")
	w.shelve(t, product, "2028-06-30", 12500, 30)
	d := newWard(t, w)
	d.verify()
	stay := d.admit("R-RETURN", "B-RETURN")
	indent, err := raiseWardIndent(t, w, d, stay, map[string]int{product: 5})
	require.NoError(t, err)
	sale := uuid.Must(uuid.NewV7()).String()
	issue := do(w.r, "PUT", salePath("/"+sale), "pharmacist", issueBody(product, stay.occupancy, indent.id, 2))
	require.Equal(t, http.StatusCreated, issue.Code, issue.Body.String())
	issueList := do(w.r, "GET", licencePath("/ward-indents/"+indent.id+"/issues?limit=1"), "pharmacist", "")
	require.Equal(t, http.StatusOK, issueList.Code, issueList.Body.String())
	var invoices struct {
		Data []struct {
			SaleID        string `json:"sale_id"`
			InvoiceNumber string `json:"invoice_number"`
		}
	}
	require.NoError(t, json.Unmarshal(issueList.Body.Bytes(), &invoices))
	require.Len(t, invoices.Data, 1)
	require.Equal(t, sale, invoices.Data[0].SaleID)
	require.NotEmpty(t, invoices.Data[0].InvoiceNumber)
	creditPath := licencePath("/credit-notes/" + uuid.Must(uuid.NewV7()).String())
	body := strings.Replace(returnBody(sale, 1, w.quarantine, 1250), `"kind":"cash"`, `"kind":"admission_account"`, 1)
	posted := do(w.r, "PUT", creditPath, "pharmacist", body)
	require.Equal(t, http.StatusCreated, posted.Code, posted.Body.String())
	replayed := do(w.r, "PUT", creditPath, "pharmacist", body)
	require.Equal(t, http.StatusOK, replayed.Code, replayed.Body.String())
	detail := do(w.r, "GET", licencePath("/ward-indents/"+indent.id), "pharmacist", "")
	require.Equal(t, http.StatusOK, detail.Code, detail.Body.String())
	var balances struct {
		Lines []struct {
			IssuedUnits   int `json:"issued_units"`
			ReturnedUnits int `json:"returned_units"`
		}
	}
	require.NoError(t, json.Unmarshal(detail.Body.Bytes(), &balances))
	require.Len(t, balances.Lines, 1)
	require.Equal(t, 2, balances.Lines[0].IssuedUnits)
	require.Equal(t, 1, balances.Lines[0].ReturnedUnits)
	require.NoError(t, catalogueTx(t, w.db, func(tx *gorm.DB) error {
		var units, reversals int64
		if err := tx.Raw(`SELECT COALESCE(sum(quantity_units),0) FROM pharmacy_stock_movements WHERE tenant_id=? AND outlet_id=? AND location_id=? AND kind='return'`, testutil.TenantA, pharmaOutlet, w.quarantine).Scan(&units).Error; err != nil {
			return err
		}
		require.EqualValues(t, 1, units, "returned units remain in quarantine")
		if err := tx.Raw(`SELECT count(*) FROM outbox_events WHERE subject=? AND payload->'data'->>'sale_id'=?`, "helivanta.in.pharmacy.admission_charge_reversed.v1", sale).Scan(&reversals).Error; err != nil {
			return err
		}
		require.EqualValues(t, 1, reversals, "a replay cannot reverse the admission charge twice")
		return nil
	}))
	foreign := do(w.r, "GET", licencePath("/ward-indents/"+indent.id+"/issues"), "foreign", "")
	require.Equal(t, http.StatusNotFound, foreign.Code, foreign.Body.String())
}

func TestWardIndentFinalIssueClosesAutomatically(t *testing.T) {
	w := newSaleWorld(t, true)
	product := w.product(t, "TEST-IND-COMPLETE", "none")
	w.shelve(t, product, "2028-06-30", 12500, 30)
	d := newWard(t, w)
	d.verify()
	stay := d.admit("R-COMPLETE", "B-COMPLETE")
	indent, err := raiseWardIndent(t, w, d, stay, map[string]int{product: 2})
	require.NoError(t, err)
	sale := uuid.Must(uuid.NewV7()).String()
	body := issueBody(product, stay.occupancy, indent.id, 2)
	posted := do(w.r, "PUT", salePath("/"+sale), "pharmacist", body)
	require.Equal(t, http.StatusCreated, posted.Code, posted.Body.String())
	status, issued := wardIndentState(t, w, indent.id)
	require.Equal(t, 2, issued)
	require.Equal(t, "closed", status, "fulfilling every line completes the indent without another command")
	replay := do(w.r, "PUT", salePath("/"+sale), "pharmacist", body)
	require.Equal(t, http.StatusOK, replay.Code, replay.Body.String())
	require.NoError(t, catalogueTx(t, w.db, func(tx *gorm.DB) error {
		var closed int64
		if err := tx.Raw(`SELECT count(*) FROM outbox_events WHERE subject='helivanta.in.pharmacy.ward_indent_closed.v1' AND payload->'data'->>'indent_id'=?`, indent.id).Scan(&closed).Error; err != nil {
			return err
		}
		require.EqualValues(t, 1, closed, "replaying the final issue records one closure")
		return nil
	}))
}

func TestWardIndentQueuePagesOldestRequestsFirst(t *testing.T) {
	w := newSaleWorld(t, true)
	product := w.product(t, "TEST-IND-QUEUE", "none")
	d := newWard(t, w)
	d.verify()
	stay := d.admit("R-QUEUE", "B-QUEUE")
	first, err := raiseWardIndent(t, w, d, stay, map[string]int{product: 2})
	require.NoError(t, err)
	second, err := raiseWardIndent(t, w, d, stay, map[string]int{product: 2})
	require.NoError(t, err)
	path := licencePath("/ward-indents?status=open&limit=1")
	response := do(w.r, "GET", path, "pharmacist", "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var page struct {
		Data []struct{ ID string }
		Page struct {
			HasMore    bool   `json:"has_more"`
			NextCursor string `json:"next_cursor"`
		}
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &page))
	require.Len(t, page.Data, 1)
	require.Equal(t, first.id, page.Data[0].ID)
	require.True(t, page.Page.HasMore)
	response = do(w.r, "GET", path+"&cursor="+url.QueryEscape(page.Page.NextCursor), "pharmacist", "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &page))
	require.Len(t, page.Data, 1)
	require.Equal(t, second.id, page.Data[0].ID)
	require.False(t, page.Page.HasMore)
}

func TestWardIndentCompletionEvidenceFailureRollsBackSale(t *testing.T) {
	w := newSaleWorld(t, true)
	product := w.product(t, "TEST-IND-ATOMIC", "none")
	w.shelve(t, product, "2028-06-30", 12500, 30)
	d := newWard(t, w)
	d.verify()
	stay := d.admit("R-ATOMIC", "B-ATOMIC")
	indent, err := raiseWardIndent(t, w, d, stay, map[string]int{product: 2})
	require.NoError(t, err)
	require.NoError(t, w.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_indent_completion_outbox_failure", SQL: `ALTER TABLE outbox_events ADD CONSTRAINT test_indent_completion_outbox_failure CHECK(subject<>'helivanta.in.pharmacy.ward_indent_closed.v1') NOT VALID`}}))
	sale := uuid.Must(uuid.NewV7()).String()
	response := do(w.r, "PUT", salePath("/"+sale), "pharmacist", issueBody(product, stay.occupancy, indent.id, 2))
	require.Equal(t, http.StatusServiceUnavailable, response.Code, response.Body.String())
	require.Contains(t, response.Body.String(), "audit_unavailable")
	status, issued := wardIndentState(t, w, indent.id)
	require.Equal(t, "open", status)
	require.Zero(t, issued, "failure to record completion rolls back the stock issue")
	response = do(w.r, "GET", salePath("/"+sale), "pharmacist", "")
	require.Equal(t, http.StatusNotFound, response.Code, "the admission must not be billed when completion evidence fails")
}
