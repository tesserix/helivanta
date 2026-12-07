export const scope = { tenantId: "018f8f5b-1111-7111-8111-111111111111", subject: "TEST-worker" };
export const choice = {
  owner_tenant_id: scope.tenantId,
  duty_id: "019a55c0-1111-7111-8111-111111111112",
  employer_id: "019a55c0-1111-7111-8111-111111111113",
  location_id: "019a55c0-1111-7111-8111-111111111114",
  employer_name: "TEST Independent Pharmacy",
  location_name: "TEST Main Outlet",
  location_code: "TEST-MAIN",
  time_zone: "Asia/Kolkata",
  country_code: "IN",
  template_key: "pharmacy.inventory_receiver.v1",
  template_label: "Outlet receiving and stock history",
  assigned_permissions: [
    "pharmacy.stock.read",
    "pharmacy.stock.receive",
    "drugmaster.stock_reference.read",
  ],
  snapshot_version: 2,
  authority_epoch: 1,
  expires_at: "2030-01-01T00:00:00Z",
};
export const sibling = {
  ...choice,
  duty_id: "019a55c0-1111-7111-8111-111111111115",
  location_id: "019a55c0-1111-7111-8111-111111111116",
  location_name: "TEST Second Outlet",
  location_code: "TEST-SECOND",
};
export const page = (data: unknown[], cursor: string | null = null) => ({
  data,
  page: { has_more: cursor !== null, next_cursor: cursor },
});
