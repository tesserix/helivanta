// A non-secret note, in this tab only, that a password-setup page has just
// asked the server to park a sign-in session (#1778). It holds no handle or
// credential: the handle is an HttpOnly cookie. /login uses it to decide
// whether to ask the server to resume, and consumes it either way.
//
// The value names the journey that set it (#1937 D2): customer signup or a
// staff invitation. It is cosmetic beyond the resume itself: a missing,
// unknown or unreadable value means no resume and no progress indicator,
// never a broken sign-in.
const KEY = "helivanta.setupResume";

export type SetupJourney = "signup" | "staff";

function read(): SetupJourney | null {
  const value = window.sessionStorage.getItem(KEY);
  return value === "signup" || value === "staff" ? value : null;
}

export function markSetupResume(journey: SetupJourney): void {
  try {
    window.sessionStorage.setItem(KEY, journey);
  } catch {
    // Storage refused: sign-in simply asks for the password again.
  }
}

// peekSetupResume reads without consuming, so a render may call it safely.
export function peekSetupResume(): SetupJourney | null {
  try {
    return typeof window === "undefined" ? null : read();
  } catch {
    return null;
  }
}

export function takeSetupResume(): SetupJourney | null {
  try {
    const journey = read();
    window.sessionStorage.removeItem(KEY);
    return journey;
  } catch {
    return null;
  }
}
