import { useEffect, useState } from "react";

/** True once `on` has stayed true for `ms`: for indicators a quick answer shouldn't flash. */
export function useDelayed(on: boolean, ms: number): boolean {
  const [passed, setPassed] = useState(false);
  useEffect(() => {
    if (!on) return;
    const timer = window.setTimeout(() => setPassed(true), ms);
    return () => {
      window.clearTimeout(timer);
      setPassed(false);
    };
  }, [on, ms]);
  return on && passed;
}
