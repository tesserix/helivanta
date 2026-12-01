import { Check } from "lucide-react";

// The five screens of customer signup, across /signup, /signup/verify and the
// first security setup on /login (#1937 D2). Copy approved by the owner.
const STEPS = [
  { id: "organisation", label: "Organisation" },
  { id: "you", label: "You" },
  { id: "verify", label: "Verify email" },
  { id: "password", label: "Password" },
  { id: "secure", label: "Secure account" },
] as const;

export type SignupStage = (typeof STEPS)[number]["id"];

// Labels stay visible at every width: the list wraps rather than hiding them.
export function SignupProgress({ current }: { current: SignupStage }) {
  const at = STEPS.findIndex((step) => step.id === current);
  return (
    <ol aria-label="Signup progress" className="flex flex-wrap gap-x-4 gap-y-1.5 text-xs">
      {STEPS.map((step, index) => {
        const done = index < at;
        const now = index === at;
        return (
          <li
            key={step.id}
            aria-current={now ? "step" : undefined}
            className={`inline-flex items-center gap-1.5 ${
              now
                ? "font-semibold text-foreground"
                : done
                  ? "text-foreground"
                  : "text-muted-foreground"
            }`}
          >
            {done ? (
              <Check aria-hidden className="size-3.5 shrink-0" />
            ) : (
              <span
                aria-hidden
                className={`size-1.5 shrink-0 rounded-full ${now ? "bg-foreground" : "bg-border"}`}
              />
            )}
            {step.label}
            {done && <span className="sr-only"> completed</span>}
          </li>
        );
      })}
    </ol>
  );
}
