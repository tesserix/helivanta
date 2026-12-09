export const ACCOUNT_LOGOUT_ORIGIN =
  "https://helivanta-development-737498657979.auth.ap-south-1.amazoncognito.com";
export function accountOnlyMode(): boolean {
  const value = process.env.HELIVANTA_ACCOUNT_ONLY;
  if (value === undefined || value === "" || value === "false") return false;
  if (value === "true") return true;
  throw new Error("Invalid account surface configuration");
}
